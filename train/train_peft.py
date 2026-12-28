#!/usr/bin/env python3
"""Fallback: LoRA with PyTorch on Apple's MPS (transformers + peft), plain loop.

    python train_peft.py --model models/hf --data data --out out/peft --iters 1000

Batch size 1, bf16 weights, loss only on the assistant answer. Resumes from --out when it
holds a checkpoint. Needs transformers >= 5.2.0 (first release with qwen3_5).
"""
import argparse
import json
import math
import random
import sys
import time
from pathlib import Path

import torch
import torch.nn.functional as F
from peft import LoraConfig, get_peft_model, get_peft_model_state_dict, set_peft_model_state_dict
from transformers import AutoTokenizer, Qwen3_5ForCausalLM

TARGETS = [
    "in_proj_qkv", "in_proj_z", "out_proj",          # Gated DeltaNet layers
    "q_proj", "k_proj", "v_proj", "o_proj",          # attention layers
    "gate_proj", "up_proj", "down_proj",             # MLP
]
IGNORE = -100


def encode(tok, messages, max_len):
    """Token ids and labels. The prompt is rendered the way the server renders it
    (enable_thinking false), and must be an exact prefix of the whole conversation."""
    prompt = tok.apply_chat_template(
        messages[:-1], tokenize=False, add_generation_prompt=True, enable_thinking=False
    )
    full = tok.apply_chat_template(messages, tokenize=False)
    if not full.startswith(prompt):
        raise ValueError("the chat template does not render the prompt as a prefix of the example")
    p = tok(prompt, add_special_tokens=False)["input_ids"]
    a = tok(full[len(prompt):], add_special_tokens=False)["input_ids"]
    ids = (p + a)[:max_len]
    return ids, ([IGNORE] * len(p) + a)[:max_len]


def load(tok, path, max_len):
    out = []
    for n, line in enumerate(open(path), 1):
        if line.strip():
            ids, labels = encode(tok, json.loads(line)["messages"], max_len)
            if any(x != IGNORE for x in labels[1:]):
                out.append((ids, labels))
            else:
                print(f"{path.name}:{n}: skipped, the prompt alone fills {max_len} tokens")
    return out


def loss_on(model, example, device):
    ids, labels = (torch.tensor(x, device=device) for x in example)
    lm = model.get_base_model()  # LoRA layers are inside it
    hidden = lm.model(input_ids=ids[None], use_cache=False).last_hidden_state[0, :-1]
    target = labels[1:]
    keep = target != IGNORE  # logits only where needed: 248,320 floats per position
    return F.cross_entropy(lm.lm_head(hidden[keep]).float(), target[keep])


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--model", required=True)
    p.add_argument("--data", type=Path, required=True)
    p.add_argument("--out", type=Path, required=True)
    p.add_argument("--iters", type=int, default=1000, help="examples to train on in total")
    p.add_argument("--accum", type=int, default=4)
    p.add_argument("--lr", type=float, default=1e-4)
    p.add_argument("--rank", type=int, default=16)
    p.add_argument("--alpha", type=int, default=32)
    p.add_argument("--last-layers", type=int, default=16, help="train only the last N of 32 layers")
    p.add_argument("--max-len", type=int, default=3072)
    p.add_argument("--save-every", type=int, default=100)
    p.add_argument("--val", type=int, default=20)
    a = p.parse_args()
    if a.save_every % a.accum:
        sys.exit("--save-every must be a multiple of --accum")

    device = "mps" if torch.backends.mps.is_available() else sys.exit("no MPS device")
    torch.manual_seed(0)
    tok = AutoTokenizer.from_pretrained(a.model)
    train = load(tok, a.data / "train.jsonl", a.max_len)
    valid = load(tok, a.data / "valid.jsonl", a.max_len)[: a.val]
    print(f"{len(train)} training and {len(valid)} validation examples")

    model = Qwen3_5ForCausalLM.from_pretrained(a.model, dtype=torch.bfloat16).to(device)
    model.config.use_cache = False
    n = model.config.num_hidden_layers
    model = get_peft_model(model, LoraConfig(
        r=a.rank, lora_alpha=a.alpha, lora_dropout=0.05, bias="none", task_type="CAUSAL_LM",
        target_modules=TARGETS, layers_to_transform=list(range(n - a.last_layers, n)),
    ))
    base = model.get_base_model()
    base.gradient_checkpointing_enable(gradient_checkpointing_kwargs={"use_reentrant": False})
    model.print_trainable_parameters()
    params = [x for x in model.parameters() if x.requires_grad]
    opt = torch.optim.AdamW(params, lr=a.lr, weight_decay=0.01)

    start, state_file = 0, a.out / "trainer.pt"
    if state_file.exists():
        s = torch.load(state_file, map_location="cpu", weights_only=True)
        set_peft_model_state_dict(model, s["adapter"])
        opt.load_state_dict(s["optimizer"])
        start = s["iteration"]
        print(f"resuming at {start}")

    def order(epoch):
        idx = list(range(len(train)))
        random.Random(epoch).shuffle(idx)
        return idx

    def save(it):
        a.out.mkdir(parents=True, exist_ok=True)
        model.save_pretrained(a.out)  # adapter_model.safetensors + adapter_config.json
        tmp = state_file.with_suffix(".tmp")
        torch.save({"adapter": get_peft_model_state_dict(model),
                    "optimizer": opt.state_dict(), "iteration": it}, tmp)
        tmp.replace(state_file)

    model.train()
    t0, seen, total, count = time.time(), 0, 0.0, 0
    for it in range(start + 1, a.iters + 1):
        epoch, pos = divmod(it - 1, len(train))
        example = train[order(epoch)[pos]]
        loss = loss_on(model, example, device)
        (loss / a.accum).backward()
        value = loss.item()
        if not math.isfinite(value):
            sys.exit(f"loss is {value} at iteration {it}; last checkpoint is in {a.out}")
        total, count, seen = total + value, count + 1, seen + len(example[0])
        if it % a.accum == 0:
            torch.nn.utils.clip_grad_norm_(params, 1.0)
            opt.step()
            opt.zero_grad(set_to_none=True)
        if it % 10 == 0 or it == a.iters:
            mem = torch.mps.driver_allocated_memory() / 1e9
            print(f"iter {it}  loss {total / count:.3f}  {seen / (time.time() - t0):.0f} tok/s  "
                  f"memory {mem:.1f} GB", flush=True)
            total, count = 0.0, 0
        if it % a.save_every == 0 or it == a.iters:
            save(it)
            if valid:
                model.eval()
                with torch.no_grad():
                    v = sum(loss_on(model, e, device).item() for e in valid) / len(valid)
                model.train()
                print(f"iter {it}  validation loss {v:.3f}  saved to {a.out}", flush=True)


if __name__ == "__main__":
    main()
