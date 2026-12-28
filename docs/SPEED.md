# Making `frognano-4b` faster: what failed and what worked

> This is the write-up of the speed-up work of 27 December 2026, copied here so that the whole record is in one place.
> **The code and raw results it names are not on this branch.** They are on the branch `nanofrog-moe-backup` of this
> repository (commit `c710701`): `git fetch origin nanofrog-moe-backup && git worktree add ../speed FETCH_HEAD`. A repository of
> its own (`nanofrog-moe`) was asked for by the owner and does not exist yet. The same experiments, entry by entry with
> their lessons, are in [EXPERIMENTS.md](EXPERIMENTS.md), Phase 13.
>
> **In three lines:** turning the dense model into a mixture of experts without retraining **failed** (faster per token,
> five times slower per finished task). Quantizing below 4 bits, n-gram lookup and a separate draft model gained little or
> nothing. What **worked**: the model's own draft head (about 1.4 to 1.5 times the writing speed, no loss seen), reusing the
> start of the prompt (first token after 9 s where it took 36 s), and four requests at once (3.3 times the output; the harness does not use it yet).
> All of it measured on 4 CPU cores without a GPU; none of it on a Mac.


Making Microsoft's FrogNano-4B-2609 (a dense 4B coding-agent model based on Qwen3.5-4B) faster on a small CPU machine,
with every claim measured.

Two questions were asked:

1. Can the dense model be turned into a sparse mixture of experts (MoE) that runs faster?
2. If not, what is the best speed-up that keeps the quality?

## Results in short

| | Verdict |
|---|---|
| Dense MLP to MoE, **exact** conversion that runs on unmodified llama.cpp | **Works.** With all experts used it reproduces the dense model within numerical noise. |
| MoE **without retraining**, fewer experts used | **Fails on quality.** Faster per token, but the model's predictions change far more than under 4-bit quantization, tool choice gets worse and it stops ending its turns. |
| Quantization level | Hardly changes speed on this CPU. It changes quality a lot: 8-bit keeps 97 % of the full model's top predictions, 4-bit 87 %. |
| **Speculative decoding with the model's own multi-token head** (`--spec-type draft-mtp`) | **Best validated method for one request at a time.** About 1.5× faster writing (1.3–1.9× by workload). Coding results not worse: 23 of 24 first drafts pass with it, 19 of 24 without. Its output is not bit-identical to the plain model on longer prompts. |
| 8-bit file + the head | **Recommended when there is memory**: faster than plain 4-bit *and* much closer to the full model. |
| Several requests at once | Four at once write 18 tokens/s in total, 3.3× one request. The head adds nothing on top of that. |
| Reusing the prompt's prefix | Time to the first token on a 2,300-token prompt: 36 s → 9 s. On by default in `llama-server`. |

No GPU and no training were available. What would need them is listed under [Limits](#limits-and-what-is-not-verified).

## The machine

4 virtual cores of an Intel Xeon at 2.3 GHz (AVX-512, VNNI), no GPU, 16 GB RAM of which 14.3 GB usable, Linux.
Runtime: llama.cpp at commit `237d044`, CPU build, 4 threads. The machine is shared and noisy: the same run repeated differs
by up to ±15 %, so speeds are given as ranges or with their spread.

## The model

FrogNano-4B-2609: 32 layers (three linear-attention "Gated DeltaNet" layers, then one full-attention layer, eight times),
hidden size 2560, MLP hidden size 9216 with a gated SiLU MLP (`down(silu(gate·x) * up·x)`), vocabulary 248,320, plus one extra
block that predicts further tokens (the "MTP" block). The MLPs hold about 2.3 of the 3.9 billion weights (60 %), attention and
DeltaNet about 22 %, the output layer about 16 %. So even a perfect MoE that runs a third of each MLP can speed writing up by
at most about 1.7×.

Weights are public (Apache-2.0). The training data is not, so calibration text was built here (see `corpus.py`): agent
conversations in the model's own chat format, with its own system prompt and its five tools, about Python source files.

## 1. Dense to MoE

### The conversion is exact

A neuron of the MLP is one row of `gate`, one row of `up` and one column of `down`, and the MLP's output is the **sum** over
neurons. Any split of the 9216 neurons into groups is therefore exact when all groups are evaluated and added with weight 1.

llama.cpp already has the architecture `qwen35moe`. Its MLP computes

    softmax(router·x) → top-k → weights normalized to sum 1 → Σ weight_e · expert_e(x)   +   sigmoid(g·x) · shared(x)

`moefy.py` writes a GGUF for it in which every chosen expert ends up with weight exactly 1:

* the router is scaled so that its logits stay below 0.001: the order of the experts (and so the choice) is unchanged, while
  the k normalized weights all become 1/k; `down` of the experts is multiplied by k;
* the gate of the shared group is set to 0, so `sigmoid` gives 0.5; `down` of the shared group is multiplied by 2.

Checks:

| Check | Result |
|---|---|
| Tensor arithmetic, all experts used, against the dense MLP (`verify.py`) | relative difference at most 2.6e-4 (the F16 number format) |
| Normalized weights against 1/k | off by at most 3.6e-4 |
| Whole model, all 8 experts used, against the dense BF16 model (`llama-perplexity --kl-divergence`) | mean KL 0.0007, same top token 99.6 % |
| Noise floor: the dense model itself stored as F16 against BF16 | mean KL 0.0012, same top token 99.7 % |

So the converted model with all experts equals the dense one within the noise of the number format.

### Which neurons go together, and the router

Default setting: 1024 neurons that always run (those that add most on average) + 8 experts of 1024 neurons, 2 used per token,
so a third of each MLP runs. Neurons are grouped by balanced k-means on what each neuron adds to the output token by token,
so that neurons that matter for the same tokens share an expert. The router is a ridge regression from the MLP's input to how
much each expert adds. Both are fitted on 23,753 tokens of calibration text pushed through the dense model
(`actdump/`, a small llama.cpp example that records every MLP's input). Nothing is trained by gradient descent.

### It loses too much

Part of each MLP's output that is lost (squared error over squared size, on held-out tokens), mean over the 32 layers
(range in brackets), with a third of the neurons running:

| Choice of experts (2 of 8) | Output lost |
|---|---|
| shared neurons only (1/9 of the MLP) | 0.56 (0.32–0.72) |
| random experts | 0.41 (0.21–0.52) |
| **fitted router** | **0.35 (0.11–0.47)** |
| best possible choice of experts (oracle) | 0.34 (0.11–0.46) |
| always the same best third of the neurons, no routing at all | 0.25–0.45 (5 layers sampled) |
| each token's own best third of the neurons (oracle, not runnable) | 0.02–0.06 (5 layers sampled) |

The router is close to the best that any router could do with these experts, and that best is poor. The loss does not come
from the router. It comes from the structure: for one token the important neurons are spread over all experts, and grouping
by co-activation finds little to group. Finer experts do not help (16, 32, 64 or 128 experts at the same third: 0.22–0.45),
nor do experts that share neurons with one expert per kind of token (0.19–0.44). Only a neuron-by-neuron choice comes close
to the dense output, and a runtime cannot make that choice cheaply: choosing from the gate values alone gives 0.16–0.22 after
already paying a third of the MLP.

End to end, against the full-precision dense model on held-out agent text:

| Model | Same top token | Mean KL |
|---|---|---|
| MoE, 8 of 8 experts | 99.6 % | 0.0007 |
| MoE, 6 of 8 | 78.2 % | 0.96 |
| MoE, 4 of 8 | 71.6 % | 1.49 |
| MoE, 2 of 8 | 63.9 % | 2.26 |
| MoE, 2 of 8, then 4-bit | 62.4 % | 2.39 |
| for comparison: dense, 4-bit (Q4_K_M) | 87.1 % | 0.34 |

Even 6 of 8 experts, which saves only 22 % of the MLP, is worse than 4-bit quantization.

### Its speed is real but smaller than the parameter count suggests

4-bit files, 4 threads, `llama-bench`, three repetitions:

| Model | Writing, tokens/s | Reading a 512-token prompt, tokens/s |
|---|---|---|
| dense (run first) | 5.47 ± 0.42 | 60.4 ± 0.8 |
| dense (run last) | 5.05 ± 0.52 | 55.9 ± 0.8 |
| MoE, 8 of 8 (all neurons, routing overhead only) | 5.24 ± 0.07 | **30.7 ± 0.3** |
| MoE, 2 of 8 (a third of the neurons) | 6.55 ± 0.95 | 62.4 ± 0.5 |

* Writing with a third of the MLP is about **1.25×** faster (single server runs gave 1.4–1.6×), against 1.7× in theory.
* Reading a prompt is **not** faster: each token of a batch goes to its own experts, which is slow. With all experts used
  it takes twice as long as dense, and a third of the neurons only brings it back to the dense speed.

### End to end it is slower

Twelve requests that each need one tool (`toolcalls.py`):

| Setting | Valid tool calls | Right tool | Tokens written | Time |
|---|---|---|---|---|
| dense 4-bit | 12 / 12 | 8 | 568 | 133 s |
| MoE 2 of 8, 4-bit | 11 / 12 | 6 | 3600 | 650 s |

The MoE model no longer ends its turn after the tool call and runs to the token limit every time. Faster per token, five
times slower per task.

**Verdict:** MoE conversion without retraining underperforms. The papers that report success (MoEfication, sparse
upcycling) fine-tune or distil after the split; the converter here gives the exact starting point for that
(see [Limits](#limits-and-what-is-not-verified)).

## 2. What does work

### Quantization: memory against quality, not speed

All files made from the BF16 weights with the public importance matrix. "Same top token" and KL are against the
full-precision model on held-out agent text. Speed: one server run each on a 56-token and a 2313-token prompt, 128 new
tokens (noisy, see above); peak memory with an 8192-token context.

| Level | File | Same top token | Mean KL | Writing, tokens/s | Peak memory |
|---|---|---|---|---|---|
| Q8_0 | 4.6 GB | **97.3 %** | 0.026 | 5.8 / 5.5 (4.3 ± 0.3 in `llama-bench`) | 9.6 GB |
| Q6_K | 3.6 GB | 93.2 % | 0.19 | 4.3 / 4.0 | 7.2 GB |
| Q5_K_M | 3.2 GB | 90.3 % | 0.23 | 3.3 / 4.0 | 6.5 GB |
| Q4_K_M | 2.8 GB | 87.1 % | 0.34 | 6.1 / 5.2 (5.3 ± 0.5 in `llama-bench`) | 5.8 GB |
| Q4_K_M without importance matrix | 2.8 GB | 84.4 % | 0.54 | 5.1 / 5.2 | 5.8 GB |
| IQ4_XS | 2.6 GB | 86.3 % | 0.45 | 5.5 / 5.0 | 5.4 GB |
| Q4_0 | 2.6 GB | 84.4 % | 0.62 | 8.4 / 5.0 | 5.4 GB |
| Q3_K_M | 2.3 GB | 80.1 % | 0.89 | 6.4 / 5.6 | 4.0 GB |

* This model is sensitive to quantization: the usual 4-bit file changes the top prediction on 13 % of the tokens.
* Going below 4 bits buys no speed here and costs quality. Q5 and Q6 are slower than both Q4 and Q8 on this CPU.
* Q8_0 is the one clear quality step. Alone it writes at 0.8–1.0× the speed of Q4_K_M.

### Speculative decoding with the model's own head

FrogNano ships with a small extra block that guesses the next few tokens. llama.cpp can use it to draft tokens that the full
model then checks in one batch (`--spec-type draft-mtp`). On a CPU this pays because writing one token at a time is limited
by reading all weights from memory once per token, while a batch of 4 reads them once.

Tokens written per second (time to the first token in seconds), 4-bit file unless said otherwise:

| Setting | 56-token prompt | 2313-token prompt | same prompt again, prefix reused | edit a file (700 tokens out) |
|---|---|---|---|---|
| plain (three runs) | 5.5–5.8 (1.0) | 3.9–5.1 (36–38) | 4.1–4.3 (8.9–9.4) | 4.2–5.4 (13) |
| **own head, 3 tokens drafted** | **9.4** (0.9) | **6.1** (39) | **6.7** (9.8) | **8.1** (14) |
| own head, 2 drafted | 6.4 | | | 7.2 |
| own head, 5 drafted | 5.8 | | | 9.1 |
| own head + n-gram lookup | 6.7 | 5.9 | 6.4 | 8.1 |
| draft model Qwen3.5-0.8B | 5.7 | 4.8 | 5.6 | **10.6** |
| n-gram lookup (`ngram-mod`) | 6.3 | 4.1 | 4.3 | 6.5 |
| n-gram lookup (`ngram-map-k`) | 4.6 | 5.1 | 5.4 | 6.2 |
| **8-bit, plain** | 5.4 (1.0) | 4.6 (36) | | 5.0 (12) |
| **8-bit, own head** | **9.3** (1.1) | **7.3** (39) | | **10.2** (13) |

* The own head is the only method that helps on every workload: 67–96 % of its drafts are accepted (84 of 126 on prose,
  518 of 540 when re-emitting a file).
* A separate draft model helps only when the output copies its input (edits), costs 1.4 GB more memory and 17 s more to load.
* n-gram lookup helps only on edits, and less than the head.
* Time to the first token does not change: speculation speeds up writing, not reading the prompt. Reusing the prefix of the
  previous request (on by default in `llama-server`) is what cuts it, here from 36 s to 9 s.
* **It is not bit-identical to the plain model.** Greedy text: of 16 comparisons 13 were identical and 3 departed at a
  close word choice ("default settings" 0.44 / "default behavior" 0.42). Token by token (`probcmp.py`): on a 56-token
  prompt every probability is identical; on prompts of 200 tokens and more the probability of the chosen token shifts,
  by 0.002 in the median and by up to 0.05 at a few positions (0.15 once). The cause is not the drafting: llama.cpp
  computes the linear-attention layers in another way when it must be able to roll back rejected drafts, and a separate
  draft model shows the same shifts. Reading the prompt in other batch sizes changed nothing, and n-gram lookup changed
  nothing in this test.
  Every accepted token is still the choice of the full model as computed that way. Whether the shift costs anything was
  tested on coding work below: it does not show.

Quality under the head:

| Setting | Valid tool calls | Right tool | Time for the 12 requests |
|---|---|---|---|
| 4-bit plain | 12 / 12 | 8 | 133 s |
| 4-bit + own head | 12 / 12 | 9 | 94 s |
| 8-bit + own head | 12 / 12 | 8 | 80 s |

Coding work. First, 24 first drafts (three small programs, 8 seeds each, temperature 0.6, 4-bit file), each run against
the examples shown in the task and against a check that was not shown:

| Setting | Pass the shown examples | Pass the unseen check | Time for 24 drafts | Characters per second |
|---|---|---|---|---|
| plain | 19 / 24 | 22 / 24 | 1393 s | 20.3 |
| own head | **23 / 24** | 23 / 24 | **932 s** | **29.7** |

Then six small programs in a loop that drafts, runs the examples and asks for a repair with the failing output, up to 8
requests each (one seed per request, so this is one sample per setting):

| Setting | Pass the shown examples | Pass the unseen check | Requests |
|---|---|---|---|
| 4-bit plain (three runs: two of this loop with two 4-bit files, one with fresh drafts only) | 6 / 6 each time | 4 / 6 each time | 14–15 |
| 4-bit + own head | 4 / 6 | 3 / 6 | 23 |
| 8-bit + own head | 5 / 6 | 4 / 6 | 19 |

The loop looked bad for the head: two programs (`twins`, `mdhtml`) took more requests or ran out of them. That is what
led to the token-by-token comparison above and to the 24-draft test, which has 4 times the sample and shows no loss.
With one seed per request a single different draft decides a whole program, so read the loop table as "no evidence of a
gain in quality from 8-bit or of a loss from the head at this sample size", not as a ranking. The loop itself is a
prototype of [untildone](https://github.com/KakkoiDev/untildone) and not part of this repository; its raw results are
in `results/tasks-*.jsonl` and `results/drafts.jsonl`.

**In a whole agent run.** The same six programs, once each, with the untildone harness itself (10 minutes per program,
commit `7ec9250`), the same 4-bit file served plainly and then with the head:

| | Plain | With the head |
|---|---|---|
| Tokens per second while writing (all replies of the six runs) | 5.46 | **7.77** (1.42×) |
| Seconds waiting for the first token, in total | 257 | 269 |
| Programs that pass the unseen check | 2 / 6 | 2 / 6 |
| Runs that ended inside 10 minutes | 5 / 6 | 4 / 6 |
| Whole time of the six runs | 1752 s | 1739 s |

Writing is 1.4 times as fast in real agent traffic, close to the 1.5 measured on single requests. The runs are not
shorter by that much: about a quarter of a reply's time is the wait for the first token, which the head does not
change, and a run that does not get its program right uses its 10 minutes either way. Where both arms needed the same
number of turns the run was 9 to 17 % shorter (`columns` 88 → 76 s, `logstats` 158 → 131 s, `twins` 197 → 179 s).
One run per program says nothing about quality; see the 24 drafts above for that. Raw results:
`results/harness-plain.jsonl`, `results/harness-mtp.jsonl`.

### Several requests at once

`llama-server -np 4`, four short requests at the same time, 4 threads, 4-bit file:

| Setting | Tokens per second, all four together | Peak memory |
|---|---|---|
| one request, plain | 5.5 | 5.8 GB |
| four requests, plain | **18.0** | 6.8 GB |
| four requests, own head | 18.2 | 7.2 GB |

One token for four requests reads the weights from memory once, as one token for one request does. That is the same
effect the head uses, so the two do not add up. For work that can be split (several files, several tasks in a queue),
running requests side by side is the largest speed-up measured here.

### Recommended settings

With 12 GB of memory or more:

```bash
llama-server -m FrogNano-4B-2609-Q8_0.gguf --jinja -c 8192 --spec-type draft-mtp --spec-draft-n-max 3
```

With less (about 6 GB at an 8192-token context):

```bash
llama-server -m FrogNano-4B-2609-Q4_K_M.gguf --jinja -c 8192 --spec-type draft-mtp --spec-draft-n-max 3
```

The GGUF must still contain the extra block (tensors `blk.32.*`); the public quantized files do. Leave prompt caching on
and keep the start of the prompt (system prompt, tools, files already read) unchanged between requests.

## Reproduce

Needs: a llama.cpp checkout built for CPU, Python 3 with numpy, and the `gguf` Python package (or `GGUF_PY` pointing at
`llama.cpp/gguf-py`). `LLAMA_BIN` is the folder with the llama.cpp programs.

```bash
# 0. the dense model in full precision, and the importance matrix (any FrogNano-4B-2609 GGUF repository that has them)
#    -> models/frognano-4b-bf16.gguf, models/frognano-4b-imatrix.gguf

# 1. calibration and evaluation text in the model's own chat format (needs a running llama-server with the model, for its chat template)
python3 corpus.py http://127.0.0.1:8160 data path/to/FrogNano/frognano/harness/leaf/tools.py

# 2. record every MLP's input on the calibration text
cp -r actdump path/to/llama.cpp/examples/ && echo 'add_subdirectory(actdump)' >> path/to/llama.cpp/examples/CMakeLists.txt
cmake -B build -DLLAMA_BUILD_EXAMPLES=ON && cmake --build build --target llama-actdump
ACTDUMP_ALL=1 ACTDUMP_OUT=acts/x $LLAMA_BIN/llama-actdump -m models/frognano-4b-bf16.gguf -f data/calib.txt -c 768 -b 768 -ub 768 -t 4

# 3. convert: 1024 shared neurons + 8 experts, 2 used
python3 moefy.py --dense models/frognano-4b-bf16.gguf --acts acts/x --experts 8 --used 2 --shared 1024 \
    --splits work/split --out models/moe-e8k2-f16.gguf --report work/moe-e8k2.json
$LLAMA_BIN/llama-quantize models/moe-e8k2-f16.gguf models/moe-e8k2-q4.gguf Q4_K_M

# 4. correctness: all experts must give the dense model
python3 moefy.py --dense models/frognano-4b-bf16.gguf --partition order --used 8 --out models/moe-all-f16.gguf
python3 verify.py models/frognano-4b-bf16.gguf models/moe-all-f16.gguf
$LLAMA_BIN/llama-perplexity -m models/frognano-4b-bf16.gguf -f data/eval-small.txt -c 512 -b 512 --kl-divergence-base work/base.kld
$LLAMA_BIN/llama-perplexity -m models/moe-all-f16.gguf   -f data/eval-small.txt -c 512 -b 512 --kl-divergence-base work/base.kld --kl-divergence

# 5. speed and quality of everything
python3 bench.py --label dense --model models/dense-Q4_K_M-imat.gguf --out work/speed.jsonl
python3 bench.py --label mtp   --model models/dense-Q4_K_M-imat.gguf --out work/speed.jsonl -- --spec-type draft-mtp --spec-draft-n-max 3
./quants.sh .                      # all quantization levels
./spec.sh models/dense-Q4_K_M-imat.gguf path/to/qwen3.5-0.8b.gguf work/speed-spec.jsonl
python3 toolcalls.py --label mtp --model models/dense-Q4_K_M-imat.gguf --tools path/to/tools.py --out work/toolcalls.jsonl -- --spec-type draft-mtp
python3 probcmp.py --model models/dense-Q4_K_M-imat.gguf --out work/probcmp.json -- --spec-type draft-mtp --spec-draft-n-max 3
python3 bench.py --label par4 --model models/dense-Q4_K_M-imat.gguf --out work/speed-par.jsonl --parallel 4
python3 summarize.py work          # the tables
```

`analysis/` holds the three studies behind "it loses too much": `spread.py` (how concentrated an MLP's output is),
`tokenexp.py` (experts that share neurons), `gatesel.py` (neuron-by-neuron choice from the gate values).
`results/` holds the raw numbers of the runs reported here.

## Limits and what is not verified

* **No retraining.** 4 CPU cores cannot distil or fine-tune a 4B model. The result "MoE loses too much" is for a
  training-free conversion only. The obvious next step on a GPU: start from `moefy.py`'s output (exact at 8 of 8), train
  routers and experts against the dense model's outputs (distillation), and lower the number of experts used step by step.
  Whether that recovers FrogNano's quality is not known.
* **Small evaluation.** KL and "same top token" come from about 1,800 scored tokens of synthetic agent conversations.
  Tool calls: 12 requests. Coding tasks: six small programs. None of this is SWE-bench; the differences reported are large
  compared with what such a small test can resolve, but small differences (for example Q5 against Q6) are not reliable.
* **One machine.** A CPU with slow memory, no GPU. On a GPU the picture changes: memory is no longer what limits writing,
  so speculation gains less, and 8-bit costs more.
* **Noisy timing.** Shared virtual machine; repeated runs differ by up to ±15 %.
* **Batched requests**: one measurement each (four short requests, 128 tokens each), not repeated.
* **Speculation is not bit-identical** to the plain model on longer prompts (see above). No loss showed in 24 drafts and
  12 tool calls; a loss too small for that sample cannot be excluded. Whether the other way of computing the
  linear-attention layers is only a different order of the same arithmetic was not established.
* **The extra block and MoE.** The converter drops the extra multi-token block, so an MoE file cannot use
  `--spec-type draft-mtp`. Per-layer numbers of experts would need a small change in llama.cpp, which uses one number for
  all layers.
* The three papers this work follows (MoEfication, sparse upcycling, upcycling LLMs into MoE) could not be opened from
  the build machine; they are followed from memory.

## Files

| File | What it does |
|---|---|
| `moefy.py` | dense GGUF → MoE GGUF (`qwen35moe`), with the analysis numbers per layer |
| `verify.py` | tensor-level check of the conversion's arithmetic |
| `actdump/` | llama.cpp example that records every MLP's input |
| `corpus.py` | builds the calibration and evaluation text |
| `bench.py` | four workloads through `llama-server`: speed, time to first token, peak memory |
| `quants.sh`, `spec.sh`, `spec2.sh` | the quantization and speculative-decoding comparisons |
| `toolcalls.py` | twelve requests that each need one of the model's five tools |
| `probcmp.py`, `problen.py`, `tie.py` | is a speculative run the same model? probabilities token by token, by prompt length, and at the points where the text departs |
| `summarize.py` | tables from the raw files |
| `analysis/` | why a training-free split loses so much |
| `results/` | raw numbers |

FrogNano is Microsoft's model; this repository contains no weights.
