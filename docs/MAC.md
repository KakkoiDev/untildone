# Carrying the Blood work on, on a Mac

For a session (a person or an agent) that runs on a Mac with a GPU. The cloud machine all of this was measured on has four CPU
cores and no GPU: a whole Blood file takes the 4B model 100 to 200 seconds there, and ten minutes per app is three or four files.
A Mac with Metal runs the same model many times faster. Two things can only be done there: a bench at a speed that is fair to the
model, and training.

Read first: [AGENTS.md](../AGENTS.md), [docs/BLOOD.md](BLOOD.md) (what was built and measured), and the Blood entries at the end
of [docs/EXPERIMENTS.md](EXPERIMENTS.md).

## 1. Set up

```bash
git clone -b blood https://github.com/KakkoiDev/untildone
```

```bash
cd untildone && go build -o untildone ./cmd/untildone
```

Blood, with the installer its README names (version 0.0.25 is what was measured; `blood --version` says which one you have):

```bash
curl -fsSL https://blood-lang.org/install.sh | sh
```

The model is `microsoft/FrogNano-4B-2609` on Hugging Face, as a 4-bit GGUF file. With llama.cpp (`brew install llama.cpp`):

```bash
llama-server -m FROGNANO.gguf --alias frognano-4b --port 8152 -c 8192 -np 1 -ngl 99 --jinja --reasoning-budget 0 --chat-template-kwargs '{"enable_thinking":false}'
```

Thinking is off on purpose: with it this model spent its turns thinking. Ollama works too (`--url http://127.0.0.1:11434/v1`).

## 2. The same bench, at the Mac's speed

The six Blood tasks are in `bench/cases-blood/` (the task, the files it starts from, a reference solution, and the check the
model never sees).

```bash
./untildone bench run bench/cases-blood --model frognano-4b --runs 3 --hours 0.17 --url http://127.0.0.1:8152/v1 --out blood-mac.jsonl
```

`--hours 0.17` is ten minutes per run. A line of `blood-mac.jsonl` holds `case`, `status`, `exit`, `turns`, `seconds`,
`passed`, `hidden_failed`, `hidden_lines`. What was measured on the cloud machine, one run per app: 0 of 6 passed; one app ended
by itself. The question for the Mac: with the time per file no longer the limit, how many pass?

One rule at a time: `UNTILDONE_WITHOUT=passed-on` (or any name from `docs/BENCH.md`) in front of the command turns one rule off.

## 3. Teaching the model Blood (prepared, never run)

Everything is in `train/`; `train/README.md` is the guide. In short:

- **Data:** `train/data/`, 5,810 examples and 1.6 million tokens, made from Blood's repository (MIT) by
  `train/prepare.py`: whole programs proven by test cases, repairs judged by the compiler, library facts, functions, tests.
- **Never train on `bench/cases-blood/` or `bench/cases-apps/`**, or the bench measures nothing. The data leaves them out.
- **How:** `cd train && ./train.sh 0`, then `1`, `3`, `4`, `5`, `6`, `7`. A low-rank adapter (LoRA) with mlx-lm, merged into
  the original weights, converted to GGUF, quantized to 4 bits. The model is a hybrid (Gated DeltaNet and attention), so two
  things in the plain tools go wrong; `train/TOOLCHAIN.md` says which and how the scripts avoid them.
- **Not verified:** that any training step runs on a Mac. The scripts were checked against the tools' source code only.
- **Then:** section 2 again with the trained model, under its own name (`frognano-4b-blood`).
- **What to expect:** 49 of the 88 refusals the model was asked to repair were knowledge (a type, a method name). That is what
  training changes. It is not measured.

The same six apps in Python, for comparison, are in `bench/cases-apps` (5 of 12 runs right on the cloud CPU).
Run them with Blood **off** the `PATH`: where Blood is installed the harness refuses programs in any other language.

## 4. Write down what you find

In `docs/EXPERIMENTS.md`, in the form of the entries there: setup, table, verdict, lesson. A result that is not written down has
to be measured again.
