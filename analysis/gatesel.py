"""gatesel.py: neuron-level choice that a runtime could afford. The gate products Wg·x are computed for all neurons (a third of
the MLP's cost); from them alone the neurons to finish are chosen, and Wu and Wd are evaluated for those only.
Loss of the MLP's output on held-out tokens, by the share of neurons finished, for three ways to choose:
  gate    : largest |silu(gate_j)| * scale_j, scale_j = ||Wd column j|| * typical |up_j| (root mean square on calibration tokens)
  lowrank : a rank-r predictor of the contribution from x (r = 64, 256), fitted by least squares, no gate needed
  oracle  : the true contribution (needs the whole MLP: the limit)"""
import sys, json, numpy as np
import os
sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..'))
from moefy import weights, acts, silu, GGUFReader
dense, prefix, out = sys.argv[1:4]
reader = GGUFReader(dense)
res = {}
for layer in [int(v) for v in sys.argv[4].split(',')]:
    wg, wu, wd = weights(reader, layer)
    x = acts(prefix, layer, wg.shape[1], 8000)
    n_val = 1500
    tr, va = slice(0, x.shape[0] - n_val), slice(x.shape[0] - n_val, x.shape[0])
    gate, up = silu(x @ wg.T), x @ wu.T
    h = gate * up
    col = np.linalg.norm(wd, axis=0)
    scale = col * np.sqrt((up[tr].astype(np.float64) ** 2).mean(0)).astype(np.float32)
    full = h[va] @ wd.T
    denom = float((full.astype(np.float64) ** 2).sum())
    scores = {'gate': np.abs(gate[va]) * scale, 'oracle': np.abs(h[va]) * col}
    target = np.log(np.abs(h[tr]) * col + 1e-9)
    for r in (64, 256):
        # reduced-rank regression: ridge solution projected on its top r output directions
        a = x[tr].astype(np.float64); gram = a.T @ a; gram[np.diag_indices_from(gram)] += 1e-2 * np.trace(gram) / a.shape[1]
        mean = target.mean(0)
        b = np.linalg.solve(gram, a.T @ (target - mean).astype(np.float64))          # n_embd × n_ff
        fitted = a @ b
        _, _, vt = np.linalg.svd(fitted[:3000], full_matrices=False)
        v = vt[:r].T                                                               # n_ff × r
        scores[f'lowrank{r}'] = ((x[va].astype(np.float64) @ b) @ v) @ v.T + mean
    row = {}
    for frac in (0.125, 0.25, 1 / 3, 0.5):
        n = int(round(frac * wg.shape[0]))
        for name, s in scores.items():
            thr = -np.partition(-s, n - 1, axis=1)[:, n - 1:n]
            approx = (h[va] * (s >= thr)) @ wd.T
            row[f'{name}_{frac:.2f}'] = float(((full - approx).astype(np.float64) ** 2).sum() / denom)
    res[layer] = row
    print(f'layer {layer}: ' + ' | '.join(name + ' ' + ' '.join(f"{row[f'{name}_{f:.2f}']:.3f}" for f in (0.125, 0.25, 1 / 3, 0.5)) for name in scores), flush=True)
json.dump(res, open(out, 'w'), indent=1)
