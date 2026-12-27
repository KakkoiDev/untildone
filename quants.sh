#!/bin/bash
# quants.sh: the same model at several quantization levels: distance from the full-precision model, speed, size.
# Usage: quants.sh DIR   (DIR holds models/frognano-4b-bf16.gguf, models/frognano-4b-imatrix.gguf, data/eval-small.txt, work/base-bf16-small.kld)
D=$1; B=${LLAMA_BIN:?set LLAMA_BIN to the folder with llama-quantize, llama-perplexity and llama-server}; C=$(dirname "$0")
for q in ${QUANTS:-Q8_0 Q6_K Q5_K_M Q4_K_M Q4_0 IQ4_XS Q3_K_M}; do
  f=$D/models/dense-$q-imat.gguf
  [ -s "$f" ] || "$B/llama-quantize" --imatrix "$D/models/frognano-4b-imatrix.gguf" "$D/models/frognano-4b-bf16.gguf" "$f" $q 4 > "$D/work/q-$q.log" 2>&1
  "$B/llama-perplexity" -m "$f" -f "$D/data/eval-small.txt" -c 512 -b 512 -t 4 --kl-divergence-base "$D/work/base-bf16-small.kld" --kl-divergence > "$D/work/kl-$q-imat.log" 2>&1
  echo "== $q $(stat -c %s "$f") bytes $(grep -E 'Mean    KLD|Same top p' "$D/work/kl-$q-imat.log" | tr -s ' ' | tr '\n' ' ')"
  python3 "$C/bench.py" --server "$B/llama-server" --label $q-imat --model "$f" --out "$D/work/speed-quants.jsonl" --only short,long 2>&1 | cut -c1-260
  case " ${KEEP:-Q4_K_M} " in *" $q "*) ;; *) rm -f "$f";; esac
done
