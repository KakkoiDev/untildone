"""tokenexp.py: experts that may share neurons. The tokens are put into E kinds; the expert of a kind holds the neurons that add
most for tokens of that kind; every token runs the shared neurons and ONE expert (top-1).
Prints the part of the MLP's output that is lost on held-out tokens, by E and by the share of neurons that run."""
import sys, json, numpy as np
import os
sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..'))
from moefy import weights, hidden, acts, GGUFReader
dense, prefix, out = sys.argv[1:4]
reader = GGUFReader(dense)
rng = np.random.default_rng(1)
def kmeans(f, groups, iters=25):
    centers = f[rng.choice(f.shape[0], groups, replace=False)].copy()
    for _ in range(iters):
        a = np.argmax(f @ centers.T, axis=1)
        for g in range(groups):
            if (a == g).any(): centers[g] = f[a == g].mean(0)
            else: centers[g] = f[rng.integers(f.shape[0])]
        centers /= np.linalg.norm(centers, axis=1, keepdims=True) + 1e-12
    return np.argmax(f @ centers.T, axis=1), centers
res = {}
for layer in [int(v) for v in sys.argv[4].split(',')]:
    wg, wu, wd = weights(reader, layer)
    x = acts(prefix, layer, wg.shape[1], 12000)
    n_val = 2000
    h = hidden(x, wg, wu)
    c2 = (np.abs(h) * np.linalg.norm(wd, axis=0)) ** 2
    tr, va = slice(0, x.shape[0] - n_val), slice(x.shape[0] - n_val, x.shape[0])
    full = h[va] @ wd.T
    denom = float((full.astype(np.float64) ** 2).sum())
    mean_all = c2[tr].mean(0)
    shared_n = 1024
    shared = np.argsort(-mean_all)[:shared_n]
    xn = x / (np.linalg.norm(x, axis=1, keepdims=True) + 1e-12)
    # tokens described by which neurons carry them (reduced to 256 random directions), for the second way to make kinds
    proj = rng.standard_normal((c2.shape[1], 256)).astype(np.float32) / 16
    sig = np.sqrt(c2) @ proj
    sig /= np.linalg.norm(sig, axis=1, keepdims=True) + 1e-12
    row = {}
    for groups in (4, 8, 16, 32, 64):
        for how in ('input', 'neurons'):
            if how == 'input':
                kind_tr, centers = kmeans(xn[tr], groups)
                kind_va = np.argmax(xn[va] @ centers.T, axis=1)
            else:
                kind_tr, _ = kmeans(sig[tr], groups)
                onehot = np.eye(groups, dtype=np.float64)[kind_tr]
                a = x[tr].astype(np.float64); gram = a.T @ a; gram[np.diag_indices_from(gram)] += 1e-2 * np.trace(gram) / a.shape[1]
                router = np.linalg.solve(gram, a.T @ (onehot - onehot.mean(0))).T
                kind_va = np.argmax(x[va] @ router.T.T if False else x[va].astype(np.float64) @ router.T, axis=1)
                row[f'{how}_E{groups}_router_right'] = float((np.argmax(a @ router.T, axis=1) == kind_tr).mean())
            for frac in (0.25, 1 / 3, 0.5):
                n = int(round(frac * wg.shape[0])) - shared_n
                approx = np.zeros_like(full)
                for g in range(groups):
                    sel = kind_va == g
                    if not sel.any(): continue
                    energy = c2[tr][kind_tr == g].mean(0) if (kind_tr == g).sum() > 3 else mean_all
                    energy = energy.copy(); energy[shared] = -1
                    keep = np.concatenate([shared, np.argsort(-energy)[:n]])
                    approx[sel] = h[va][sel][:, keep] @ wd[:, keep].T
                row[f'{how}_E{groups}_{frac:.2f}'] = float(((full - approx).astype(np.float64) ** 2).sum() / denom)
    res[layer] = row
    for how in ('input', 'neurons'):
        print(f'layer {layer} kinds by {how}:', ' | '.join(f'E={g}: ' + ' '.join(f"{row[f'{how}_E{g}_{f:.2f}']:.3f}" for f in (0.25, 1 / 3, 0.5)) for g in (4, 8, 16, 32, 64)), flush=True)
    print('   router right (training tokens):', {g: round(row[f'neurons_E{g}_router_right'], 2) for g in (4, 8, 16, 32, 64)}, flush=True)
json.dump(res, open(out, 'w'), indent=1)
