#!/usr/bin/env python3
"""mlx_lm.lora with a training path that fits this model. Takes the same flags.

    python train_mlx.py --config lora.yaml --train ...

Why not plain `mlx_lm.lora`: in mlx-lm 0.32.2 the Gated DeltaNet layers (24 of the
32 layers here) have no backward pass for their Metal kernel, so training loops over
the sequence token by token and keeps a 2 MB state per token and layer. The author of
mlx-lm pull request 1870 measured 31 GB for ONE layer at 2,048 tokens. This file
replaces that loop with the chunk-wise form from that pull request.

It also stops the run when a loss is not finite, writes metrics.jsonl next to the
adapter, and pads batches to multiples of 128 so that mx.compile sees few shapes.
"""
import importlib
import importlib.metadata
import json
import math
import sys
import time
from pathlib import Path

import mlx.core as mx

TESTED_MLX_LM = "0.32.2"
PAD_TO = 128
CHUNK = 64


# --- Adapted from ml-explore/mlx-lm pull request 1870 (commit 3b04b9f), MIT licence,
# --- Copyright (c) Apple Inc. and contributors.
def _unit_tri_inv(m):
    """Inverse of a unit lower-triangular matrix, built from matmuls only."""
    n = m.shape[-1]
    if n == 1:
        return mx.ones_like(m)
    h = n // 2
    a, c, b = m[..., :h, :h], m[..., h:, :h], m[..., h:, h:]
    a_inv, b_inv = _unit_tri_inv(a), _unit_tri_inv(b)
    lower = -(b_inv @ c @ a_inv)
    zeros = mx.zeros_like(mx.swapaxes(lower, -1, -2))
    return mx.concatenate(
        [
            mx.concatenate([a_inv, zeros], axis=-1),
            mx.concatenate([lower, b_inv], axis=-1),
        ],
        axis=-2,
    )


def gated_delta_chunkwise(q, k, v, g, beta, state=None, chunk_size=CHUNK):
    """Same result as gated_delta_ops, but one step per chunk instead of per token.

    S_t = g_t S_{t-1} + u_t k_t^T,  u_t = b_t (v_t - g_t S_{t-1} k_t),  y_t = S_t q_t
    q, k: [B, T, Hk, Dk]   v: [B, T, Hv, Dv]   g, beta: [B, T, Hv]   S: [B, Hv, Dv, Dk]
    """
    B, T, Hk, Dk = q.shape
    Hv, Dv = v.shape[-2:]
    out_dtype = q.dtype
    if state is None:
        state = mx.zeros((B, Hv, Dv, Dk), dtype=mx.float32)
    if (r := Hv // Hk) > 1:
        q = mx.repeat(q, r, -2)
        k = mx.repeat(k, r, -2)

    q, k, v = (mx.swapaxes(x, 1, 2).astype(mx.float32) for x in (q, k, v))
    g = mx.swapaxes(g, 1, 2).astype(mx.float32)
    beta = mx.swapaxes(beta, 1, 2).astype(mx.float32)

    pad = (-T) % chunk_size
    if pad:  # padding neither decays the state (g = 1) nor writes to it (beta = 0)
        widths = [(0, 0), (0, 0), (0, pad), (0, 0)]
        q, k, v = (mx.pad(x, widths) for x in (q, k, v))
        g = mx.pad(g, widths[:3], constant_values=1.0)
        beta = mx.pad(beta, widths[:3])

    n_chunks = q.shape[2] // chunk_size
    shape = (B, Hv, n_chunks, chunk_size)
    q, k, v = (x.reshape(*shape, -1) for x in (q, k, v))
    g, beta = g.reshape(shape), beta.reshape(shape)

    cumulative = mx.cumsum(mx.log(mx.maximum(g, 1e-30)), axis=-1)
    causal = mx.tril(mx.ones((chunk_size, chunk_size), dtype=mx.bool_))
    strict = mx.tril(mx.ones((chunk_size, chunk_size), dtype=mx.bool_), -1)
    eye = mx.eye(chunk_size, dtype=mx.float32)

    # ratios[j, i] = G_j / G_i for i <= j, zero above the diagonal. The inner where
    # keeps exp() finite there; otherwise its gradient becomes 0 * inf = NaN.
    deltas = cumulative[..., :, None] - cumulative[..., None, :]
    ratios = mx.where(causal, mx.exp(mx.where(causal, deltas, -1e30)), 0.0)
    gammas = mx.exp(cumulative)

    ys = []
    s = state.astype(mx.float32)
    for c in range(n_chunks):
        q_c, k_c, v_c = q[:, :, c], k[:, :, c], v[:, :, c]
        beta_c, gamma_c, ratio_c = beta[:, :, c], gammas[:, :, c], ratios[:, :, c]
        k_t = mx.swapaxes(k_c, -1, -2)
        s_t = mx.swapaxes(s, -1, -2)
        system = eye + mx.where(strict, beta_c[..., :, None] * (k_c @ k_t) * ratio_c, 0.0)
        u = _unit_tri_inv(system) @ (
            beta_c[..., None] * (v_c - gamma_c[..., None] * (k_c @ s_t))
        )
        attn = mx.where(causal, (q_c @ k_t) * ratio_c, 0.0)
        ys.append(gamma_c[..., None] * (q_c @ s_t) + attn @ u)
        tail = ratio_c[..., -1, :]
        s = gamma_c[..., -1, None, None] * s + mx.swapaxes(tail[..., None] * u, -1, -2) @ k_c

    y = mx.stack(ys, axis=2).reshape(B, Hv, n_chunks * chunk_size, Dv)
    if pad:
        y = y[:, :, :T]
    return mx.swapaxes(y, 1, 2).astype(out_dtype), s
# --- end of the adapted part


def self_check(reference):
    """Compare outputs and gradients with mlx-lm's own per-token loop."""
    mx.random.seed(0)
    T, Hk, Hv, D = 100, 2, 4, 32
    unit = lambda x: x / mx.sqrt((x * x).sum(axis=-1, keepdims=True))
    args = [
        unit(mx.random.normal((1, T, Hk, D))),
        unit(mx.random.normal((1, T, Hk, D))),
        mx.random.normal((1, T, Hv, D)),
        mx.random.uniform(low=0.05, high=0.999, shape=(1, T, Hv)),
        mx.random.uniform(low=0.05, high=0.95, shape=(1, T, Hv)),
    ]
    w = mx.random.normal((1, T, Hv, D))

    def run(fn):
        loss = lambda *a: (fn(*a)[0] * w).sum()
        value = fn(*args)[0]
        return [value, *mx.grad(loss, argnums=(0, 1, 2, 3, 4))(*args)]

    worst = 0.0
    for a, b in zip(run(reference), run(gated_delta_chunkwise)):
        worst = max(worst, (mx.abs(a - b).max() / mx.maximum(mx.abs(a).max(), 1e-6)).item())
    print(f"[train_mlx] chunk-wise vs per-token, worst relative difference: {worst:.2e}")
    if not worst < 1e-3:  # also catches NaN
        sys.exit("[train_mlx] the chunk-wise path does not match mlx-lm; not training")


def patch_gated_delta():
    gd = importlib.import_module("mlx_lm.models.gated_delta")
    if hasattr(gd, "gated_delta_chunkwise") or hasattr(gd, "gated_delta_chunked"):
        print("[train_mlx] this mlx-lm has its own chunk-wise training path; no patch")
        return
    original = gd.gated_delta_ops
    self_check(original)

    def ops(q, k, v, g, beta, state=None, mask=None):
        if mask is None and g.ndim == 3 and q.shape[1] > 1:
            return gated_delta_chunkwise(q, k, v, g, beta, state)
        return original(q, k, v, g, beta, state, mask)

    # gated_delta_update looks this name up when it is called (use_kernel=False in training)
    gd.gated_delta_ops = ops


class Reporter:
    """Receives mlx-lm's loss reports; mlx-lm prints them itself as well."""

    def __init__(self, log_dir):
        self.path = Path(log_dir) / "metrics.jsonl"
        self.start = time.time()

    def _log(self, info, key):
        row = {k: (v.tolist() if hasattr(v, "tolist") else v) for k, v in info.items()}
        row["elapsed_s"] = round(time.time() - self.start, 1)
        self.path.parent.mkdir(parents=True, exist_ok=True)
        with open(self.path, "a") as f:
            f.write(json.dumps(row) + "\n")
        if not math.isfinite(row[key]):
            sys.exit(f"[train_mlx] {key} is {row[key]} at iteration {row['iteration']}; stopped")

    def on_train_loss_report(self, info):
        self._log(info, "train_loss")
        print(
            f"[train_mlx] {info['iterations_per_second']:.3f} it/s, "
            f"peak memory {info['peak_memory']:.1f} GB",
            flush=True,
        )

    def on_val_loss_report(self, info):
        self._log(info, "val_loss")


def main():
    version = importlib.metadata.version("mlx-lm")
    if version != TESTED_MLX_LM:
        print(f"[train_mlx] warning: written against mlx-lm {TESTED_MLX_LM}, found {version}")
    patch_gated_delta()

    lora = importlib.import_module("mlx_lm.lora")
    trainer = importlib.import_module("mlx_lm.tuner.trainer")

    def padded_batches(**kw):
        limit = kw["max_seq_length"]
        for batch, lengths in trainer.iterate_batches(**kw):
            n = batch.shape[1]
            target = min(1 + PAD_TO * math.ceil((n - 1) / PAD_TO), limit)
            if target > n:  # padding on the right: causal, and outside the loss mask
                batch = mx.pad(batch, [(0, 0), (0, target - n)])
            yield batch, lengths

    lora.train = lambda **kw: trainer.train(**kw, iterate_batches=padded_batches)
    lora.get_reporting_callbacks = lambda *a, log_dir=None, **kw: Reporter(log_dir or ".")
    lora.main()


if __name__ == "__main__":
    main()
