#!/usr/bin/env python3
"""verify.py: the arithmetic of the conversion, tensor by tensor, without running a model.

  verify.py dense.gguf moe.gguf [layers, default 0,15,31]

For random inputs x it computes the dense MLP, and from the tensors of the mixture file exactly what llama.cpp computes for
qwen35moe (softmax of the router, top-k, weights normalized to sum 1, plus sigmoid(gate)·shared), and prints
  all     the relative difference when every expert is used: must be at the level of the number format (about 1e-3 for F16
          files against BF16, much more for quantized files)
  weights how far the normalized weights of the chosen experts are from 1/k (the conversion relies on this being tiny)
  used k  the relative difference with the file's own number of experts used: this is the real loss of the mixture on RANDOM
          inputs, only to show the two cases differ; the loss on real text is in the report of moefy.py"""
import sys, os, numpy as np
if os.environ.get('GGUF_PY'):                      # the gguf-py folder of a llama.cpp checkout; without it: pip install gguf
    sys.path.insert(0, os.environ['GGUF_PY'])
from gguf import GGUFReader, quants
dense, moe = GGUFReader(sys.argv[1]), GGUFReader(sys.argv[2])
layers = [int(v) for v in (sys.argv[3] if len(sys.argv) > 3 else '0,15,31').split(',')]
def tensor(reader, name):
    t = {t.name: t for t in reader.tensors}[name]
    return quants.dequantize(t.data, t.tensor_type).astype(np.float64)
silu = lambda a: a / (1 + np.exp(-a))
used = int(moe.fields['qwen35moe.expert_used_count'].contents())
rng = np.random.default_rng(0)
worst = 0.0
for layer in layers:
    wg, wu, wd = (tensor(dense, f'blk.{layer}.ffn_{k}.weight') for k in ('gate', 'up', 'down'))
    x = rng.standard_normal((64, wg.shape[1])) * 0.5
    want = (silu(x @ wg.T) * (x @ wu.T)) @ wd.T
    g = lambda kind: tensor(moe, f'blk.{layer}.ffn_{kind}.weight')
    router, eg, eu, ed = g('gate_inp'), g('gate_exps'), g('up_exps'), g('down_exps')
    experts = router.shape[0]
    shared = (silu(x @ g('gate_shexp').T) * (x @ g('up_shexp').T)) @ g('down_shexp').T
    shared *= (1 / (1 + np.exp(-(x @ g('gate_inp_shexp')))))[:, None]
    logits = x @ router.T
    probs = np.exp(logits - logits.max(1, keepdims=True)); probs /= probs.sum(1, keepdims=True)
    outs = np.stack([(silu(x @ eg[e].T) * (x @ eu[e].T)) @ ed[e].T for e in range(experts)], 1)     # tokens × experts × n_embd
    def mixture(k, scale):
        chosen = np.argsort(-probs, axis=1)[:, :k]
        w = np.take_along_axis(probs, chosen, 1); w /= w.sum(1, keepdims=True)
        y = shared + np.einsum('tk,tkd->td', w, np.take_along_axis(outs, chosen[:, :, None], 1)) * scale
        return y, float(np.abs(w * k - 1).max())
    rel = lambda y: float(np.linalg.norm(y - want) / np.linalg.norm(want))
    y_all, _ = mixture(experts, experts / used)     # the file's expert weights are multiplied by `used`: undo it for all experts
    y_used, flat = mixture(used, 1.0)
    worst = max(worst, rel(y_all))
    print(f'layer {layer:2d}: {experts} experts of {eg.shape[1]} + {g("gate_shexp").shape[0]} shared | all experts: {rel(y_all):.2e} | weights off 1/k by at most {flat:.1e} | used {used}: {rel(y_used):.3f}')
print('worst difference with all experts:', f'{worst:.2e}')
