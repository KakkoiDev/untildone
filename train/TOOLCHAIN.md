# LoRA fine-tuning of FrogNano-4B-2609 on a 32 GB Apple Silicon Mac

State of 28 December 2026. Nothing here has run on a Mac. Paths: `mlx_lm/…` = mlx-lm 0.32.2 wheel from PyPI,
`transformers/…` = 5.27.1 wheel, `lc/…` = the llama.cpp checkout (tag b13708). Copies are in `dl/`.

## In short

- **Path to use:** mlx-lm 0.32.2 with a small launcher (`train_mlx.py`), then `adapter_tools.py merge` into the original
  Hugging Face weights, then `convert_hf_to_gguf.py` and `llama-quantize`.
- **Fallback:** PyTorch on MPS (`train_peft.py`), then the same merge and conversion.
- **Two things that would have gone wrong:**
  1. Plain `mlx_lm.lora` loads the model, but its training path for the Gated DeltaNet layers needs far too much memory.
     The launcher replaces that path.
  2. `mlx_lm.fuse` followed by llama.cpp's converter gives wrong norm weights. Fusing is therefore done on the original files.

## 1. The model

| Question | Answer | Source |
|---|---|---|
| Type | `model_type: qwen3_5`, `Qwen3_5ForConditionalGeneration`; text part `qwen3_5_text`, 32 layers, every 4th is attention, the rest Gated DeltaNet | HF `config.json` |
| transformers | config says 4.57.0.dev0; the first release tag that has the code is **5.2.0** (absent in 4.57.6, 5.0.0, 5.1.0) | GitHub tags, `models/qwen3_5/modeling_qwen3_5.py` |
| Weights | safetensors, bf16, 2 shards, 9.32 GB; includes the vision tower and one MTP block | HF API; `model.safetensors.index.json` |
| Licence | weights Apache-2.0; the GitHub repository's code is MIT | model card; `LICENSE` in the repo |
| Thinking off | with `enable_thinking=false` the prompt ends in `<think>\n\n</think>\n\n`, otherwise in `<think>\n` | `chat_template.jinja`, end |

A training example without reasoning renders as `…assistant\n<think>\n\n</think>\n\n` + answer, so it starts with exactly the
prompt the server sends when thinking is off (rendered and compared here). The data needs no `<think>` tags. The
template trims leading and trailing white space of every message.

## 2. mlx-lm 0.32.2

- **Model:** `mlx_lm/models/qwen3_5.py` implements the type. It drops the vision tower and the MTP block when loading.
- **Convert:** not needed; `mlx_lm.lora --model` reads the HF folder. For an 8-bit copy:
  `mlx_lm.convert --hf-path DIR --mlx-path DIR -q --q-bits 8` (`mlx_lm/convert.py`).
- **Data:** a folder with `train.jsonl` and `valid.jsonl`; `{"messages": […]}` is recognised (`mlx_lm/tuner/datasets.py`).
- **`--mask-prompt`:** loss on the last message only. Here it also covers `</think>` and the blank line before the answer,
  which is harmless.
- **LoRA settings:** `rank`, `scale`, `dropout` and `keys` exist only in the YAML file. `scale` is alpha / rank
  (`mlx_lm/tuner/lora.py`).
- **Layers covered:** by default every `nn.Linear` in the trained layers, so all the DeltaNet, attention and MLP projections;
  never the convolution or the norms (`mlx_lm/tuner/utils.py`, `linear_to_lora_layers`). `lora.yaml` lists the modules and
  leaves out `in_proj_a` and `in_proj_b`.
- **Resume:** `--resume-adapter-file` loads adapter weights only, not the optimizer or the data position
  (`mlx_lm/lora.py`). `train.sh 4` handles this with numbered run folders and a new seed.
- **Generate:** `mlx_lm.generate --adapter-path DIR --chat-template-config '{"enable_thinking": false}'`.
- **Fuse:** `mlx_lm.fuse --dequantize` exists; `--export-gguf` accepts only llama, mixtral and mistral (`mlx_lm/fuse.py:103`).

**The memory problem.** The fast Metal kernel has no backward pass, so training uses a Python loop over all tokens
(`qwen3_5.py:193`, `gated_delta.py:590`). The author of the open pull request 1870 measured one such layer on an M4 Pro,
forward and backward:

| Tokens | Loop in 0.32.2 | Chunk-wise version |
|---:|---:|---:|
| 1,024 | 10.2 GB, 1.16 s | 0.97 GB, 0.09 s |
| 2,048 | 31.4 GB, 4.20 s | 1.74 GB, 0.23 s |
| 4,096 | 108 GB, 39 s | 4.73 GB, 0.60 s |

Source: commit ea88fdc in `github.com/ml-explore/mlx-lm`, `refs/pull/1870/head`. Open issues 1185, 1206 and 1956 have titles that report the
same trouble with Qwen3.5 LoRA; only their titles could be read from here. `train_mlx.py` contains the chunk-wise function and
compares it with mlx-lm's own loop, values and gradients, each time it starts. It refuses to train if they differ.

## 3. PyTorch fallback

- transformers' DeltaNet code is already chunk-wise (`modeling_qwen3_5.py:432`). The less common operators it needs have an
  MPS entry in PyTorch 2.16.0's `native_functions.yaml`: `linalg_solve_triangular`, `cumsum`, `triu`, `masked_fill_`,
  `softplus`, `silu`, `rsqrt`, convolution backward. Not every operator was checked; `PYTORCH_ENABLE_MPS_FALLBACK=1` is set.
- Memory, estimated: 8.4 GB of bf16 text weights plus 5 to 10 GB. Logits are computed only for the answer tokens.
- Unlike mlx-lm, `train_peft.py` resumes with optimizer state and data position.

## 4. Fine-tuning inside llama.cpp: no

`lc/examples/training` (`llama-finetune`) is a proof of concept for FP32 models and trains all weights. It cannot train this
model: `GATED_DELTA_NET` and `SSM_CONV` have no backward pass and the program aborts (`lc/ggml/src/ggml.c:7527`). An open pull
request (31258, "add CPU LoRA fine-tuning for dense and hybrid models") is not in this checkout.

## 5. Back to llama.cpp

**Whole model, recommended.** `convert_hf_to_gguf.py` handles it with `Qwen3_5TextModel` (`lc/conversion/qwen.py:763`):

    python adapter_tools.py merge --base models/hf --adapter out/adapters/run-001 --out out/merged
    python llama.cpp/convert_hf_to_gguf.py out/merged --outtype bf16 --outfile out/gguf/frognano-blood-bf16.gguf
    llama.cpp/build/bin/llama-quantize out/gguf/frognano-blood-bf16.gguf out/gguf/frognano-blood-Q4_K_M.gguf Q4_K_M

**Why not `mlx_lm.fuse`.** The HF files store most norm weights as w and use 1 + w. mlx-lm adds the 1 when loading
(`qwen3_5.py:371`) and saves it that way; llama.cpp's converter adds 1 again (`lc/conversion/qwen.py:484`). The result converts
from a wrong model. The MTP block is missing too, while `config.json` still announces it. The offset was confirmed on real
data: `layers.0.input_layernorm` averages 0.149 in the HF file and 1.149 in the project's GGUF.

**Adapter only (`train.sh 6b`), quicker to try but fragile.** `convert_lora_to_gguf.py` reads PEFT folders and has code for this
architecture's tensor reordering. mlx-lm adapters differ in file name, key names, transposed matrices and config keys;
`adapter_tools.py to-peft` translates them. The catch is tensor names:

| | writes / contains |
|---|---|
| The project's present GGUF files | `attn_qkv` + `attn_gate` |
| Adapter from b13708 | `attn_qkv` + `attn_gate`: matches |
| Base model converted with b13708 | `attn_qkv_gate`: the adapter is refused (`lc/src/llama-adapter.cpp:335`) |
| Adapter from current llama.cpp master | `attn_qkv_gate`: does not match the present GGUF files |

**Importance matrix.** Plain Q4_K_M is the simpler first step. For the matrix, run step 6 with `CALIB=text.txt`; it calls
`llama-imatrix -m bf16.gguf -f text.txt -o imatrix.gguf --parse-special -ngl 99` and then `llama-quantize --imatrix`. Do not reuse
the old matrix: the weights have changed and it has no entry for `attn_qkv_gate`. Compare the tuned plain Q4_K_M with an untuned
plain Q4_K_M, not with the present imatrix file, or two effects get mixed.

## 6. Expectations (estimates, not measurements)

**Memory:** 8.4 GB of weights, about 3 GB for one layer's backward pass at 3,000 tokens, 3 to 5 GB for logits, plus buffers:
**about 14 to 18 GB peak** at 3,072 tokens. Close other large programs.

**Speed:** a full pass costs about 8.4 GFLOP per token, and training all layers with checkpointing about three times that. I assumed
40 % of the GPU's nominal speed, which is what mlx-lm's own 250 tokens/s figure for a 7B model on an M1 Max implies
(`mlx_lm/LORA.md`), and added the DeltaNet times from the table above. For 900-token examples and all 32 layers:

| Mac mini | tokens/s | 2 hours | 8 hours |
|---|---:|---:|---:|
| M4 | ~50 | ~400 examples | ~1,600 |
| M2 Pro | ~75 | ~600 | ~2,400 |
| M4 Pro | ~100 | ~800 | ~3,200 |

Any of these can be off by a factor of two. With `num_layers: 16` expect roughly 1.4 to 1.8 times as many. Step 3 prints the measured
rate for this Mac; use that. The tok/s column mlx-lm prints counts only answer tokens and looks lower.

## If a step fails

| Symptom | Try, in this order |
|---|---|
| Out of memory, `metal::malloc` or "Resource limit" | `max_seq_length: 2048`; `num_layers: 8`; `./train.sh 2` (8-bit weights) |
| "does not match mlx-lm; not training" | check that mlx-lm is 0.32.2 and mlx 0.32.2; otherwise use p0, p3, p4 |
| "Model type … not supported" | an old mlx-lm: delete `.venv-mlx`, run step 0; in the fallback, transformers is older than 5.2.0 |
| Loss is NaN | `learning_rate: 0.00005`, then `rank: 8`; run step 4 again, it resumes from the last good checkpoint |
| Validation loss rises while training loss falls | stop; set `ADAPTER` to a folder holding an earlier checkpoint, renamed `adapters.safetensors`, plus `adapter_config.json` |
| Converter: "BPE pre-tokenizer was not recognized" | tokenizer files in `out/merged` differ from `models/hf`; run step 6 again |
| Converter or server complains about tensors | the server's llama.cpp is older than the converter's; use one checkout for both |
| Output is garbage after conversion | first convert and run the untouched `models/hf` the same way, to tell training from conversion |

## Verified from source or by a test here

- All flags in `train.sh` against the code of mlx-lm, huggingface_hub and llama.cpp; the shell logic, including resume, was run with
  stand-ins for the tools.
- Chunk-wise function: same outputs as the token loop to 2e-6 for 1 to 777 tokens, with numpy standing in for MLX. Gradients were
  not tested here.
- Every adapted module name exists in the real model index. `merge` was tested on a small artificial model: it equals mlx-lm's own
  fuse formula to bf16 rounding, and gives the same bytes through `to-peft`.
- The chat template claim in section 1, by rendering the real template.

## Not verified (needs the Mac)

- That any training step runs, its memory, speed and loss; the launcher's patch under real MLX.
- That the installed package versions work together; that everything runs on MPS in the fallback.
- Both llama.cpp converters on real output (no PyTorch here), including whether the tokenizer is recognised.
- Whether the learned Blood knowledge survives 4-bit quantization, and whether these learning settings suit the data.
