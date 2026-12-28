#!/usr/bin/env bash
# Fine-tune microsoft/FrogNano-4B-2609 on an Apple Silicon Mac (32 GB) and bring the
# result back to llama.cpp. Lives in the repository's train/ folder.
#
#   ./train.sh 0     check the machine, make the two Python environments, build llama.cpp
#   ./train.sh 1     download the model (9.3 GB)
#   ./train.sh 2     OPTIONAL: 8-bit MLX copy, only if step 3 or 4 runs out of memory
#   ./train.sh 3     smoke test: 20 examples; fails if the loss is not finite
#   ./train.sh 4     the real training; run it again to resume
#   ./train.sh 5     three fixed prompts, without and with the adapter
#   ./train.sh 6     merge into the original weights, convert to GGUF, quantize to Q4_K_M
#   ./train.sh 6b    instead of 6: the adapter as a GGUF file for llama-server --lora
#   ./train.sh 7     print the llama-server command
#   ./train.sh p0 | p3 | p4     fallback with PyTorch: install, smoke test, training
#                    then: ADAPTER=out/peft ./train.sh 6
#
# Settings (environment variables):
#   ITERS=1000       examples to train on in total (steps 4 and p4); multiples of 100
#   ADAPTER=DIR      adapter folder for steps 5, 6, 6b; default: the newest from step 4
#   CALIB=file.txt   step 6: also make an importance matrix from this text and use it
#   LLAMA_CPP=DIR    an existing llama.cpp checkout, built, not older than tag b13708
#   PYTHON=python3.12    which Python makes the environments
set -euo pipefail
cd "$(dirname "$0")"

REPO=microsoft/FrogNano-4B-2609
REVISION=1844d06083df631f634e417938b3b8feda5f9f48   # the revision these scripts were checked against
HF=models/hf                       # original weights, bf16; also the base for merging
MLX_Q8=models/mlx-q8               # made by step 2 only
DATA=data
RUNS=out/adapters
GGUF=out/gguf
ITERS=${ITERS:-1000}
LLAMA_CPP=${LLAMA_CPP:-llama.cpp}
PYTHON=${PYTHON:-python3}
MLX=.venv-mlx/bin                  # mlx-lm wants transformers >= 5.7 ...
CONV=.venv-gguf/bin                # ... llama.cpp's converter pins 4.57.6: two environments
PEFT=.venv-peft/bin

die()  { echo "error: $*" >&2; exit 1; }
need() { [ -e "$1" ] || die "$1 is missing; run ./train.sh $2 first"; }
awake() { caffeinate -i "$@"; }    # macOS: no idle sleep while the command runs

base_model() { if [ -d "$MLX_Q8" ]; then echo "$MLX_Q8"; else echo "$HF"; fi; }

# highest numbered checkpoint in a run folder, or nothing
last_checkpoint() {
  ls "$1" 2>/dev/null | grep -E '^[0-9]{7}_adapters\.safetensors$' | sort | tail -n 1 || true
}

# newest run folder that holds a checkpoint
newest_adapter() {
  local d best=""
  for d in "$RUNS"/run-*; do
    if [ -d "$d" ] && [ -n "$(last_checkpoint "$d")" ]; then best=$d; fi
  done
  echo "$best"
}

pick_adapter() {
  ADAPTER=${ADAPTER:-$(newest_adapter)}
  [ -n "$ADAPTER" ] || die "no adapter yet; run ./train.sh 4 first or set ADAPTER"
  need "$ADAPTER/adapter_config.json" 4
}

step0() {
  [ "$(uname -s)" = Darwin ] && [ "$(uname -m)" = arm64 ] || die "this needs an Apple Silicon Mac"
  echo "macOS $(sw_vers -productVersion), $(sysctl -n machdep.cpu.brand_string)," \
       "$(( $(sysctl -n hw.memsize) / 1073741824 )) GB memory"
  [ "$(sysctl -n hw.memsize)" -ge 32000000000 ] || echo "warning: less than 32 GB; lower max_seq_length first"
  [ "$(sw_vers -productVersion | cut -d. -f1)" -ge 14 ] || die "MLX 0.32.2 has wheels for macOS 14 and later"
  local free; free=$(df -g . | awk 'NR==2 {print $4}')
  echo "${free} GB free on this disk; about 45 GB are used in the end"
  [ "$free" -ge 45 ] || die "not enough disk space"
  "$PYTHON" -c 'import sys; v = sys.version_info; print("Python %d.%d" % v[:2]); sys.exit(not (3, 11) <= v[:2] <= (3, 13))' \
    || die "need Python 3.11, 3.12 or 3.13 (set PYTHON=...)"
  command -v git >/dev/null || die "git is missing (xcode-select --install)"
  command -v cmake >/dev/null || die "cmake is missing (for example: brew install cmake)"

  [ -d .venv-mlx ] || "$PYTHON" -m venv .venv-mlx
  "$MLX/pip" install "mlx==0.32.2" "mlx-lm[train]==0.32.2" "transformers>=5.7,<6" huggingface_hub

  if [ ! -d "$LLAMA_CPP" ]; then
    git clone --depth 1 --branch b13708 https://github.com/ggml-org/llama.cpp "$LLAMA_CPP"
  fi
  if [ ! -x "$LLAMA_CPP/build/bin/llama-quantize" ] || [ ! -x "$LLAMA_CPP/build/bin/llama-imatrix" ]; then
    cmake -S "$LLAMA_CPP" -B "$LLAMA_CPP/build" -DCMAKE_BUILD_TYPE=Release
    cmake --build "$LLAMA_CPP/build" --config Release -j --target llama-server llama-quantize llama-imatrix
  fi
  [ -d .venv-gguf ] || "$PYTHON" -m venv .venv-gguf
  "$CONV/pip" install -r "$LLAMA_CPP/requirements/requirements-convert_lora_to_gguf.txt"
  echo "step 0 done"
}

step1() {
  need "$MLX/hf" 0
  "$MLX/hf" download "$REPO" --revision "$REVISION" --local-dir "$HF"
  ls -lh "$HF"
}

step2() {
  # mlx_lm.lora loads the original folder directly, so no conversion is needed. The 8-bit
  # copy saves about 4 GB; step 3 to 5 use it as soon as it exists (delete it to go back).
  # Step 6 still merges into the original bf16 weights.
  need "$HF/config.json" 1
  "$MLX/mlx_lm.convert" --hf-path "$HF" --mlx-path "$MLX_Q8" -q --q-bits 8
}

check_data() {
  need "$HF/config.json" 1
  [ -s "$DATA/train.jsonl" ] && [ -s "$DATA/valid.jsonl" ] || die "$DATA/train.jsonl or valid.jsonl is missing"
  # Every line must be a chat that ends with a non-empty assistant message; reports the lengths.
  "$MLX/python" - "$HF" "$DATA" <<'PY'
import json, sys
from transformers import AutoTokenizer
tok = AutoTokenizer.from_pretrained(sys.argv[1])
for name in ("train", "valid"):
    lengths = []
    for n, line in enumerate(open(f"{sys.argv[2]}/{name}.jsonl"), 1):
        m = json.loads(line)["messages"]
        if m[-1]["role"] != "assistant" or not m[-1]["content"].strip():
            sys.exit(f"{name}.jsonl:{n}: the last message must be a non-empty assistant message")
        prompt = tok.apply_chat_template(m[:-1], tokenize=False, add_generation_prompt=True, enable_thinking=False)
        full = tok.apply_chat_template(m, tokenize=False)
        if not full.startswith(prompt):
            sys.exit(f"{name}.jsonl:{n}: the example does not start with the prompt the server would send")
        lengths.append(len(tok(full, add_special_tokens=False)["input_ids"]))
    lengths.sort()
    print(f"{name}: {len(lengths)} examples, {sum(lengths)} tokens, median {lengths[len(lengths) // 2]}, "
          f"longest {lengths[-1]}, over 3072: {sum(x > 3072 for x in lengths)}")
PY
}

step3() {
  check_data
  rm -rf out/smoke
  awake "$MLX/python" train_mlx.py --config lora.yaml --train \
    --model "$(base_model)" --data "$DATA" --adapter-path out/smoke \
    --iters 20 --steps-per-report 5 --steps-per-eval 20 --val-batches 5 --save-every 20
  # train_mlx.py has already stopped if a loss was NaN; here: was anything reported at all?
  "$MLX/python" - <<'PY'
import json, math
rows = [json.loads(x) for x in open("out/smoke/metrics.jsonl")]
train = [r for r in rows if "train_loss" in r]
assert train and all(math.isfinite(r["train_loss"]) for r in train), "no finite training loss"
last = train[-1]
print(f"smoke test passed: loss {train[0]['train_loss']:.3f} -> {last['train_loss']:.3f}, "
      f"peak memory {last['peak_memory']:.1f} GB, {last['iterations_per_second']:.3f} examples/s "
      f"= {last['iterations_per_second'] * 7200:.0f} examples in 2 h, "
      f"{last['iterations_per_second'] * 28800:.0f} in 8 h")
PY
}

step4() {
  # mlx-lm saves the adapter but not the optimizer or the position in the data. So every
  # call is a new run folder that starts from the newest checkpoint, with a new seed (new
  # order of the examples). ITERS counts over all runs together.
  check_data
  [ $((ITERS % 100)) -eq 0 ] || die "ITERS must be a multiple of 100 (save_every in lora.yaml)"
  local d f n=0 done_iters=0 last=""
  for d in "$RUNS"/run-*; do
    [ -d "$d" ] || continue
    n=$((n + 1))
    f=$(last_checkpoint "$d")
    [ -n "$f" ] || continue
    done_iters=$((done_iters + 10#${f%%_*}))
    last=$d/$f
  done
  local left=$((ITERS - done_iters))
  echo "$done_iters of $ITERS examples done"
  [ "$left" -gt 0 ] || { echo "nothing left; raise ITERS to train more"; return 0; }
  n=$((n + 1))
  d=$RUNS/run-$(printf '%03d' "$n")
  set -- --config lora.yaml --train --model "$(base_model)" --data "$DATA" \
         --adapter-path "$d" --iters "$left" --seed "$n"
  if [ -n "$last" ]; then
    echo "resuming from $last"
    set -- "$@" --resume-adapter-file "$last"
  fi
  mkdir -p "$RUNS"
  awake "$MLX/python" train_mlx.py "$@" 2>&1 | tee "$d.log"
}

step5() {
  need "$HF/config.json" 1
  pick_adapter
  local system prompt
  # the same system message as in the training data (empty if there is none)
  system=$("$MLX/python" -c '
import json, sys
m = json.loads(open(sys.argv[1]).readline())["messages"][0]
print(m["content"] if m["role"] == "system" else "")' "$DATA/train.jsonl")
  for prompt in \
    "Write a complete Blood program that prints the numbers 1 to 10, one per line." \
    "Write a Blood function that returns the largest element of a list of integers, and a main that calls it." \
    "Write a Blood program that reads lines from standard input and prints how many words they contain."
  do
    for with in without with; do
      echo; echo "=== $with adapter: $prompt"
      set -- --model "$(base_model)" --prompt "$prompt" --max-tokens 600 --temp 0 \
             --chat-template-config '{"enable_thinking": false}'
      [ -z "$system" ] || set -- "$@" --system-prompt "$system"
      [ "$with" = without ] || set -- "$@" --adapter-path "$ADAPTER"
      "$MLX/mlx_lm.generate" "$@"
    done
  done
}

step6() {
  need "$CONV/python" 0
  need "$HF/config.json" 1
  pick_adapter
  # Not mlx_lm.fuse: see the note at the top of adapter_tools.py.
  rm -rf out/merged
  "$CONV/python" adapter_tools.py merge --base "$HF" --adapter "$ADAPTER" --out out/merged
  mkdir -p "$GGUF"
  "$CONV/python" "$LLAMA_CPP/convert_hf_to_gguf.py" out/merged --outtype bf16 --outfile "$GGUF/frognano-blood-bf16.gguf"
  if [ -n "${CALIB:-}" ]; then
    # Text for the matrix: a few hundred kB of rendered chats (code and Blood), not only Blood.
    need "$CALIB" "6 with an existing CALIB file"
    awake "$LLAMA_CPP/build/bin/llama-imatrix" -m "$GGUF/frognano-blood-bf16.gguf" -f "$CALIB" \
      -o "$GGUF/imatrix.gguf" --parse-special -ngl 99
    "$LLAMA_CPP/build/bin/llama-quantize" --imatrix "$GGUF/imatrix.gguf" \
      "$GGUF/frognano-blood-bf16.gguf" "$GGUF/frognano-blood-Q4_K_M.gguf" Q4_K_M
  else
    "$LLAMA_CPP/build/bin/llama-quantize" \
      "$GGUF/frognano-blood-bf16.gguf" "$GGUF/frognano-blood-Q4_K_M.gguf" Q4_K_M
  fi
  ls -lh "$GGUF"
  echo "out/merged (9.3 GB) can be deleted now"
}

step6b() {
  # Quicker to try, but the adapter only fits a base GGUF with the same tensor names:
  # llama.cpp b13708 writes attn_qkv + attn_gate here, which is what the project's present
  # GGUF has. A base converted with b13708 has attn_qkv_gate instead and is refused.
  need "$CONV/python" 0
  pick_adapter
  local peft=$ADAPTER
  if [ ! -f "$ADAPTER/adapter_model.safetensors" ]; then
    peft=out/peft-from-mlx
    "$CONV/python" adapter_tools.py to-peft --adapter "$ADAPTER" --out "$peft"
  fi
  mkdir -p "$GGUF"
  "$CONV/python" "$LLAMA_CPP/convert_lora_to_gguf.py" "$peft" --base "$HF" --outtype f16 \
    --outfile "$GGUF/blood-lora-f16.gguf"
  echo "use it with: llama-server -m <present FrogNano GGUF> --lora $PWD/$GGUF/blood-lora-f16.gguf ..."
}

step7() {
  cat <<TXT
$LLAMA_CPP/build/bin/llama-server -m $PWD/$GGUF/frognano-blood-Q4_K_M.gguf \\
  -ngl 99 -c 16384 --host 127.0.0.1 --port 8080 \\
  --jinja --reasoning-budget 0 --chat-template-kwargs '{"enable_thinking":false}'
TXT
}

# --- fallback: PyTorch on MPS -----------------------------------------------------------
stepp0() {
  [ -d .venv-peft ] || "$PYTHON" -m venv .venv-peft
  "$PEFT/pip" install "torch==2.16.0" "transformers==5.27.1" "peft==0.22.0"
}

run_peft() {
  need "$PEFT/python" p0
  need "$HF/config.json" 1
  # Operators without an MPS version run on the CPU instead of failing (slower).
  PYTORCH_ENABLE_MPS_FALLBACK=1 awake "$PEFT/python" train_peft.py --model "$HF" --data "$DATA" "$@"
}

stepp3() { rm -rf out/peft-smoke; run_peft --out out/peft-smoke --iters 20 --save-every 20 --val 3; }
stepp4() { mkdir -p out; run_peft --out out/peft --iters "$ITERS" 2>&1 | tee -a out/peft.log; }

case "${1:-}" in
  0|1|2|3|4|5|6|6b|7|p0|p3|p4) "step$1" ;;
  *) sed -n '2,/^set -euo/p' "$0" | sed '$d; s/^# \{0,1\}//'; exit 1 ;;
esac
