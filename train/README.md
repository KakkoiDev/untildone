# Teaching the model Blood

A small model that was never shown Blood writes Rust with Blood's keywords, and the harness cannot repair what the model
does not know (0 of 31 runs right, `docs/BLOOD.md`). This folder holds what is needed to teach it: a training set made from
Blood's own repository, and the scripts that train a LoRA adapter on an Apple Silicon Mac and bring the result back to
llama.cpp.

**State: the data is made and checked. Nothing has been trained. The training scripts have never run on a Mac.** Each step
below says what to expect; `TOOLCHAIN.md` says what was verified from the tools' source code and what was not.

## What is here

| File | What it is |
|---|---|
| `data/train.jsonl`, `data/valid.jsonl` | The training set: one chat per line, `{"messages": [system, user, assistant]}`. 5,810 examples to train on and 59 to validate with, about 1.6 million tokens: sized for one night on a Mac mini. |
| `data/stats.json` | How many examples of each kind, and the commit of Blood they were made from. |
| `data/repairs.raw.jsonl.gz` | Every repair example before formatting: the line as a model writes it, what the compiler said, the right line. |
| `programs/` | 40 small command-line programs in Blood, written for this set. Each has its task in three wordings and test cases (173 in all); `programs/verify.py` runs them all with the real compiler. `programs/NOTES.md`: what writing them taught about Blood, each point with the compiler message. |
| `prepare.py` | Makes `data/` from a checkout of Blood, `programs/` and the raw repairs. Same input, same output. |
| `repairs.py` | Makes the raw repairs: spoils one line of valid Blood the way a model that knows Rust writes it, and keeps it only when `blood check` refuses the package at exactly that line. |
| `bloodsrc.py` | Reads Blood source text (functions, doc comments, tests). Holds the list of what is left out. |
| `test_prepare.py` | Tests of the three scripts above: `python3 train/test_prepare.py`. |
| `train.sh` | The training, step by step (below). |
| `lora.yaml` | The training settings, with the reason for each. |
| `train_mlx.py`, `adapter_tools.py`, `train_peft.py` | What `train.sh` calls: the launcher for mlx-lm, the merge into the original weights, the PyTorch fallback. |
| `TOOLCHAIN.md` | How the training path was chosen: what the tools' source says, two traps and their workarounds, memory and time estimates, what to try when a step fails. |

## The data

Six kinds of example, each for something the model was seen not to know:

| Kind | Asked | Answered | Why |
|---|---|---|---|
| `program` | a task sentence, as a user writes it | the whole program | This is the job. Every program was run against its cases. |
| `repair` | seven lines of a file, the refused line, what the compiler said | the line as it must be | Rust habits: `let mut`, `::`, `&`, `as`, `String`, a missing `?`, a failure missing from `fails`. The compiler judged every one. |
| `api` | a library function by name, or by what it does | its doc and declaration | The method that does not exist; the type that does not fit. Standard library first. |
| `fn` | a function's doc comment and head | the whole function | How Blood is written, in the small. |
| `test` | a test's name | the test block | How the library is called. |
| `file` | a file's path and first comment | the whole file | How a file is laid out: namespace, `main`, `fails`, `provide`. |

The prompts of `program`, `file` and `repair` are word for word the ones the harness sends (`internal/worker/brief.go`,
`mend.go`): what is learned is asked for in the same words later.

**Left out, so that the bench still measures something:** every file of Blood whose path looks like one of the six bench
tasks (`bloodsrc.HELD_OUT`), and all of `bench/cases-blood`. Never add them. The 40 programs were written without the six.

**Not in the set:** repairs a model made in earlier runs. Nobody checked them.

**Licences:** Blood's repository is MIT; the examples are parts of it. The model's weights are Apache-2.0.

### Making the data again

Only needed after Blood changed or to change the mix. Needs Python 3.9 and, for the repairs, the `blood` compiler.

    git clone --depth 1 https://github.com/anomalyco/blood ~/blood
    python3 train/prepare.py --blood ~/blood --repairs train/data/repairs.raw.jsonl.gz --out train/data             # one night
    python3 train/prepare.py --blood ~/blood --repairs train/data/repairs.raw.jsonl.gz --out train/data --scale 4   # all there is
    python3 train/repairs.py --blood ~/blood --out repairs.raw.jsonl     # hours: it compiles a package for every example

## Training on the Mac

Needs: Apple Silicon, 32 GB, macOS 14 or later, 45 GB of free disk, Python 3.11 to 3.13, git, cmake.
Close the model server and other large programs first.

    cd train
    ./train.sh 0     # checks the machine, installs mlx-lm in its own environment, builds llama.cpp
    ./train.sh 1     # downloads the model (9.3 GB)
    ./train.sh 3     # smoke test: 20 examples. Prints the speed on this Mac: use it to choose ITERS
    ITERS=4000 ./train.sh 4      # the training. Run the same line again to resume after a stop
    ./train.sh 5     # three prompts without and with the adapter, to look at
    ./train.sh 6     # merges into the original weights, converts to GGUF, quantizes to Q4_K_M
    ./train.sh 7     # prints the llama-server command for the new file

`ITERS` is the number of examples trained on. The set has 5,810; one pass over it is `ITERS=5800`. Start with what
fits in the night at the speed step 3 printed. More than two passes over this set is likely to memorise it.

Then measure, with the server from step 7 and the same command as the baseline (`docs/MAC.md`, section 2):

    ./untildone bench run bench/cases-blood --model frognano-4b-blood --runs 3 --hours 0.17 \
        --url http://127.0.0.1:8152/v1 --out blood-mac-trained.jsonl

Give the trained model its own name (`--alias frognano-4b-blood` on the server) so that its results are never mixed with
the untrained model's.

## What to expect, and what would be a result

- **The baseline first.** Without it nothing can be said: run the six Blood tasks with the untrained model on the Mac
  before training (`docs/MAC.md`).
- A first sign that it worked, before any bench: in step 5 the trained model writes `let` and `std.text.…` where the
  untrained one writes `let mut` and `::`.
- The measure is the bench: passed runs of 18, before and after. Also worth counting from the journals: how many lines
  the harness had to ask the model to repair, and how many drafts the compiler accepted unchanged.
- If the trained model passes none either: read what the compiler refuses now. If it is still the library, train on more
  `api` and `program` examples; if the programs compile and are wrong, the problem moved from the language to the task,
  which is where Python stands today.
- Write the result into `docs/EXPERIMENTS.md` whatever it is.

## When a step fails

`TOOLCHAIN.md`, section "If a step fails", lists symptoms and what to try in which order. The two most likely:
out of memory in step 3 or 4 (lower `max_seq_length` in `lora.yaml` to 2048, then `num_layers` to 8, then `./train.sh 2`),
and "does not match mlx-lm; not training" (the fallback: `./train.sh p0`, `p3`, `p4`, then `ADAPTER=out/peft ./train.sh 6`).
