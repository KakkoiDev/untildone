#!/usr/bin/env python3
"""Bring a LoRA adapter back to the Hugging Face layout. Needs only numpy.

    adapter_tools.py merge   --base models/hf --adapter DIR --out DIR
    adapter_tools.py to-peft --adapter DIR --out DIR [--base-name NAME]

`merge` copies the original Hugging Face model and adds scale * B @ A to the weights the
adapter covers. Reads mlx-lm adapters and PEFT adapters. Everything else (norms, conv,
vision, MTP head, config, tokenizer) stays byte for byte the original.

Do not use `mlx_lm.fuse` + convert_hf_to_gguf.py for this model: mlx-lm stores the norm
weights as 1 + w, llama.cpp's converter adds 1 again, and the MTP head is missing.
"""
import argparse
import json
import re
import shutil
import struct
import sys
from pathlib import Path

import numpy as np

NAME = re.compile(r"(?:^|\.)layers\.(\d+)\.(.+)\.lora_([abAB])(?:\.default)?(?:\.weight)?$")


def read_header(path):
    with open(path, "rb") as f:
        n = struct.unpack("<Q", f.read(8))[0]
        header = json.loads(f.read(n))
    header.pop("__metadata__", None)
    return header, 8 + n


def to_f32(raw, dtype):
    if dtype == "F32":
        return raw.view("<f4").astype(np.float32)
    if dtype == "F16":
        return raw.view("<f2").astype(np.float32)
    if dtype == "BF16":
        return (raw.view("<u2").astype(np.uint32) << 16).view(np.float32)
    raise SystemExit(f"unsupported dtype {dtype}")


def from_f32(x, dtype):
    x = np.ascontiguousarray(x, dtype=np.float32)
    if dtype == "F32":
        return x.astype("<f4")
    if dtype == "F16":
        return x.astype("<f2")
    if dtype == "BF16":  # round to nearest, ties to even
        bits = x.view(np.uint32)
        return ((bits + 0x7FFF + ((bits >> 16) & 1)) >> 16).astype("<u2")
    raise SystemExit(f"unsupported dtype {dtype}")


def read_tensors(path):
    header, start = read_header(path)
    data = np.memmap(path, dtype=np.uint8, mode="r")
    for name, t in header.items():
        a, b = t["data_offsets"]
        yield name, to_f32(np.array(data[start + a : start + b]), t["dtype"]).reshape(t["shape"])


def load_adapter(folder):
    """Returns ({(layer, module): (A [r, in], B [out, r])}, rank, scale)."""
    folder = Path(folder)
    cfg = json.loads((folder / "adapter_config.json").read_text())
    if "lora_parameters" in cfg:  # mlx-lm
        if cfg.get("fine_tune_type", "lora") != "lora":
            raise SystemExit("only fine_tune_type lora is supported")
        rank, scale = cfg["lora_parameters"]["rank"], float(cfg["lora_parameters"]["scale"])
        path, mlx = folder / "adapters.safetensors", True
    else:  # PEFT
        if cfg.get("use_rslora") or cfg.get("use_dora") or cfg.get("rank_pattern") or cfg.get("alpha_pattern"):
            raise SystemExit("rslora, dora and per-module ranks are not supported")
        rank, scale = cfg["r"], cfg["lora_alpha"] / cfg["r"]
        path, mlx = folder / "adapter_model.safetensors", False
    parts = {}
    for name, x in read_tensors(path):
        m = NAME.search(name)
        if not m:
            raise SystemExit(f"unexpected tensor in the adapter: {name}")
        if not np.isfinite(x).all():
            raise SystemExit(f"{name} contains NaN or infinity; use an earlier checkpoint")
        # mlx-lm: lora_a [in, r], lora_b [r, out]. PEFT: lora_A [r, in], lora_B [out, r].
        parts.setdefault((int(m[1]), m[2]), {})[m[3].lower()] = x.T if mlx else x
    pairs = {}
    for key, p in sorted(parts.items()):
        if set(p) != {"a", "b"} or p["a"].shape[0] != rank or p["b"].shape[1] != rank:
            raise SystemExit(f"incomplete or oddly shaped pair for {key}")
        pairs[key] = (p["a"], p["b"])
    if not pairs:
        raise SystemExit("the adapter is empty")
    return pairs, rank, scale


def merge(base, adapter, out):
    base, out = Path(base), Path(out)
    pairs, rank, scale = load_adapter(adapter)
    if out.exists() and any(out.iterdir()):
        raise SystemExit(f"{out} is not empty; remove it first")
    out.mkdir(parents=True, exist_ok=True)
    for f in sorted(base.iterdir()):
        if f.is_file():
            shutil.copyfile(f, out / f.name)
    todo, biggest = dict(pairs), 0.0
    for shard in sorted(out.glob("*.safetensors")):
        header, start = read_header(shard)
        data = np.memmap(shard, dtype=np.uint8, mode="r+")
        for (layer, module), (A, B) in list(todo.items()):
            name = f"model.language_model.layers.{layer}.{module}.weight"
            if name not in header:
                continue
            t = header[name]
            a, b = (start + x for x in t["data_offsets"])
            w = to_f32(np.array(data[a:b]), t["dtype"]).reshape(t["shape"])
            if w.shape != (B.shape[0], A.shape[1]):
                raise SystemExit(f"{name}: weight {w.shape}, adapter {(B.shape[0], A.shape[1])}")
            delta = scale * (B @ A)
            biggest = max(biggest, float(np.linalg.norm(delta) / np.linalg.norm(w)))
            data[a:b] = from_f32(w + delta, t["dtype"]).reshape(-1).view(np.uint8)
            del todo[(layer, module)]
        data.flush()
        del data
    if todo:
        raise SystemExit(f"no base weight for {sorted(todo)[:4]} ...")
    print(f"merged {len(pairs)} weights (rank {rank}, scale {scale:g}) into {out}")
    print(f"largest relative change of one weight: {biggest:.4f}")
    if biggest == 0:
        raise SystemExit("the adapter changes nothing (all B are zero); was it trained?")


def write_safetensors(path, tensors):
    header, blobs, offset = {}, [], 0
    for name, x in tensors.items():
        blob = np.ascontiguousarray(x, dtype="<f4").tobytes()
        header[name] = {"dtype": "F32", "shape": list(x.shape), "data_offsets": [offset, offset + len(blob)]}
        offset += len(blob)
        blobs.append(blob)
    head = json.dumps(header).encode()
    head += b" " * (-len(head) % 8)
    with open(path, "wb") as f:
        f.write(struct.pack("<Q", len(head)) + head)
        f.writelines(blobs)


def to_peft(adapter, out, base_name):
    pairs, rank, scale = load_adapter(adapter)
    out = Path(out)
    out.mkdir(parents=True, exist_ok=True)
    tensors = {}
    for (layer, module), (A, B) in pairs.items():
        stem = f"base_model.model.model.language_model.layers.{layer}.{module}"
        tensors[f"{stem}.lora_A.weight"], tensors[f"{stem}.lora_B.weight"] = A, B
    write_safetensors(out / "adapter_model.safetensors", tensors)
    cfg = {
        "peft_type": "LORA", "task_type": "CAUSAL_LM", "base_model_name_or_path": base_name,
        "r": rank, "lora_alpha": rank * scale, "lora_dropout": 0.0, "bias": "none",
        "fan_in_fan_out": False, "inference_mode": True,
        "target_modules": sorted({m.rsplit(".", 1)[-1] for _, m in pairs}),
    }
    (out / "adapter_config.json").write_text(json.dumps(cfg, indent=2) + "\n")
    print(f"wrote {len(pairs)} pairs to {out}")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest="cmd", required=True)
    m = sub.add_parser("merge")
    m.add_argument("--base", required=True)
    m.add_argument("--adapter", required=True)
    m.add_argument("--out", required=True)
    c = sub.add_parser("to-peft")
    c.add_argument("--adapter", required=True)
    c.add_argument("--out", required=True)
    c.add_argument("--base-name", default="microsoft/FrogNano-4B-2609")
    a = p.parse_args()
    if a.cmd == "merge":
        merge(a.base, a.adapter, a.out)
    else:
        to_peft(a.adapter, a.out, a.base_name)
