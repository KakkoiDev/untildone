"""spread.py: how concentrated is the output of an MLP? For several fractions of the neurons, the part of the output that is lost
(squared error over squared size, on held-out tokens) when the neurons are chosen
  static : the same neurons for every token, those that add most on average
  token  : for every token its own best neurons (no router can do better than this)"""
import sys, json, numpy as np
import os
sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..'))
from moefy import weights, hidden, acts, GGUFReader
dense, prefix, out = sys.argv[1:4]
reader = GGUFReader(dense)
res = {}
for layer in [int(v) for v in sys.argv[4].split(',')]:
    wg, wu, wd = weights(reader, layer)
    x = acts(prefix, layer, wg.shape[1], 4000)
    h = hidden(x, wg, wu)
    col = np.linalg.norm(wd, axis=0)
    c = np.abs(h) * col
    tr, va = slice(0, 3000), slice(3000, 4000)
    order = np.argsort(-(c[tr].astype(np.float64) ** 2).mean(0))
    full = h[va] @ wd.T
    denom = float((full.astype(np.float64) ** 2).sum())
    row = {'mlp_out_over_input': float(np.linalg.norm(full) / np.linalg.norm(x[va]))}
    for frac in (0.125, 0.25, 1 / 3, 0.5, 0.75):
        n = int(round(frac * wg.shape[0]))
        keep = order[:n]
        static = h[va][:, keep] @ wd[:, keep].T
        thr = -np.partition(-c[va], n - 1, axis=1)[:, n - 1:n]
        token = (h[va] * (c[va] >= thr)) @ wd.T
        row[f'static_{frac:.3f}'] = float(((full - static).astype(np.float64) ** 2).sum() / denom)
        row[f'token_{frac:.3f}'] = float(((full - token).astype(np.float64) ** 2).sum() / denom)
    res[layer] = row
    print(layer, ' '.join(f'{k}={v:.3f}' for k, v in row.items()), flush=True)
json.dump(res, open(out, 'w'), indent=1)
