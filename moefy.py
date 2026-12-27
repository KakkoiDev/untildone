#!/usr/bin/env python3
"""moefy.py: turn the dense MLPs of a Qwen3.5-architecture GGUF (FrogNano-4B) into a mixture of experts
that an unpatched llama.cpp runs as the architecture `qwen35moe`.

  moefy.py --dense dense-bf16.gguf --acts acts/x --experts 8 --used 2 --shared 1024 --out moe-f16.gguf --report r.json
  moefy.py --dense dense-bf16.gguf --partition order --used 8 --out all-experts.gguf      # must reproduce the dense model
  moefy.py --dense dense-bf16.gguf --acts acts/x --analyze --report sweep.json            # numbers only, several settings

The dense MLP of a layer is   y = Wd · ( silu(Wg·x) * (Wu·x) )   with n_ff = 9216 hidden neurons.
A neuron j is the triple (row j of Wg, row j of Wu, column j of Wd), and y is the SUM over neurons. So any split of the neurons
into groups is exact when every group is evaluated and the results are added with weight 1:
    y = shared(x) + sum over experts e of expert_e(x)
The mixture evaluates the shared group and only `used` of the `experts` groups, chosen per token by a linear router.

How weight 1 is reached in llama.cpp's qwen35moe graph, which computes
    softmax(router·x) -> top-k -> weights / sum(weights) -> sum_e weight_e · expert_e(x),   plus  sigmoid(g·x) · shared(x):
  * the router is scaled so that its logits stay below 1e-3 in size: the order of the logits, and so the choice, is unchanged,
    and the k normalized weights are all 1/k (within 0.1 %); Wd of the experts is multiplied by k.
  * g = 0, so the gate of the shared group is sigmoid(0) = 0.5; Wd of the shared group is multiplied by 2.

Which neurons go together (--partition coact): neurons that carry weight on the same tokens are put in the same expert (balanced
k-means on what each neuron adds to the output, token by token), so that for one token most of the output comes from few experts.
The shared group takes the neurons that add most on average. The router is a ridge regression from x to how much each expert
adds for that token. Both are fitted on text run through the dense model (tool llama-actdump). Nothing is trained by gradient.
"""
import argparse, json, os, sys, time
import numpy as np
if os.environ.get('GGUF_PY'):                      # the gguf-py folder of a llama.cpp checkout; without it: pip install gguf
    sys.path.insert(0, os.environ['GGUF_PY'])
from gguf import GGUFReader, GGUFWriter, GGUFValueType, GGMLQuantizationType, quants

ARCH_IN, ARCH_OUT = 'qwen35', 'qwen35moe'
LOGIT_SIZE = 1e-3      # the largest router logit: small, so that the normalized weights are uniform

def silu(a):
    return a / (1.0 + np.exp(-a))

def weights(reader, layer):
    by = {t.name: t for t in reader.tensors}
    get = lambda kind: quants.dequantize(by[f'blk.{layer}.ffn_{kind}.weight'].data, by[f'blk.{layer}.ffn_{kind}.weight'].tensor_type).astype(np.float32)
    return get('gate'), get('up'), get('down')      # (n_ff, n_embd), (n_ff, n_embd), (n_embd, n_ff)

def hidden(x, wg, wu, chunk=2048):
    out = np.empty((x.shape[0], wg.shape[0]), np.float32)
    for a in range(0, x.shape[0], chunk):
        xs = x[a:a + chunk]
        out[a:a + chunk] = silu(xs @ wg.T) * (xs @ wu.T)
    return out

def balanced_kmeans(feats, groups, size, rng, iters=10):
    """Rows of feats (unit length) into `groups` groups of exactly `size` rows, similar rows together."""
    n = feats.shape[0]
    assign = np.empty(n, np.int64)
    assign[rng.permutation(n)] = np.arange(n) % groups
    for _ in range(iters):
        centers = np.stack([feats[assign == g].mean(0) for g in range(groups)])
        centers /= np.linalg.norm(centers, axis=1, keepdims=True) + 1e-12
        sim = feats @ centers.T
        ranked = np.argsort(-sim, axis=1)
        top = np.take_along_axis(sim, ranked[:, :2], 1)
        left, new = np.full(groups, size), np.empty(n, np.int64)
        for j in np.argsort(-(top[:, 0] - top[:, 1])):         # the rows that care most choose first
            for g in ranked[j]:
                if left[g] > 0:
                    new[j] = g; left[g] -= 1
                    break
        moved = int((new != assign).sum())
        assign = new
        if moved < n // 200:
            break
    return assign

def split(args, layer, wg, wu, wd, x, rng):
    """-> shared (indices), groups (experts × size indices), router (experts × n_embd), numbers about the split"""
    n_ff, n_embd = wg.shape
    size = (n_ff - args.shared) // args.experts
    stats = {}
    if args.partition != 'coact' or x is None:
        order = rng.permutation(n_ff) if args.partition == 'random' else np.arange(n_ff)
        shared, rest = order[:args.shared], order[args.shared:]
        router = rng.standard_normal((args.experts, n_embd)).astype(np.float32)
        return shared, rest.reshape(args.experts, size), router, stats
    h = hidden(x, wg, wu)                                      # tokens × n_ff
    colnorm = np.linalg.norm(wd, axis=0)                       # how far one unit of neuron j moves the output
    contrib = np.abs(h) * colnorm                              # tokens × n_ff: what neuron j adds for token t
    energy = (contrib.astype(np.float64) ** 2).mean(0)
    shared = np.sort(np.argsort(-energy)[:args.shared])
    rest = np.setdiff1d(np.arange(n_ff), shared)
    pick = rng.choice(x.shape[0], min(args.cluster_tokens, x.shape[0]), replace=False)
    feats = contrib[pick][:, rest].T.copy()                    # neurons × tokens
    feats /= np.linalg.norm(contrib[pick], axis=1)[None, :] + 1e-12   # every token counts the same
    feats /= np.linalg.norm(feats, axis=1, keepdims=True) + 1e-12
    assign = balanced_kmeans(feats, args.experts, size, rng)
    groups = np.stack([np.sort(rest[assign == g]) for g in range(args.experts)])
    del feats, contrib
    # what each expert adds for each token, and the router that predicts it
    n_val = max(256, x.shape[0] // 7)
    tr, va = slice(0, x.shape[0] - n_val), slice(x.shape[0] - n_val, x.shape[0])
    energy_e = np.empty((x.shape[0], args.experts), np.float32)
    outs_val = np.empty((args.experts, n_val, n_embd), np.float32)
    for g in range(args.experts):
        y = h[:, groups[g]] @ wd[:, groups[g]].T
        energy_e[:, g] = (y * y).sum(1)
        outs_val[g] = y[va]
    y_shared = h[va][:, shared] @ wd[:, shared].T
    target = np.log(energy_e + 1e-20)
    target -= target.mean(1, keepdims=True)
    a = x[tr].astype(np.float64)
    gram = a.T @ a
    gram[np.diag_indices_from(gram)] += args.ridge * np.trace(gram) / n_embd
    router = np.linalg.solve(gram, a.T @ target[tr].astype(np.float64)).T.astype(np.float32)   # experts × n_embd
    # numbers on tokens the router has not seen
    full = y_shared + outs_val.sum(0)
    denom = float((full.astype(np.float64) ** 2).sum())
    scores = x[va] @ router.T
    stats['shared_only'] = float((((full - y_shared).astype(np.float64)) ** 2).sum() / denom)
    for k in sorted({1, 2, 3, 4, args.used} & set(range(1, args.experts))):
        for name, s in (('oracle', energy_e[va]), ('router', scores), ('random', rng.standard_normal(scores.shape))):
            chosen = np.argsort(-s, axis=1)[:, :k]             # tokens × k
            mask = np.zeros((n_val, args.experts), bool)
            np.put_along_axis(mask, chosen, True, 1)
            approx = y_shared + np.einsum('etd,te->td', outs_val, mask.astype(np.float32))
            stats[f'{name}_k{k}'] = float((((full - approx).astype(np.float64)) ** 2).sum() / denom)
        hit = np.argsort(-scores, axis=1)[:, :k]
        best = np.argsort(-energy_e[va], axis=1)[:, :k]
        stats[f'overlap_k{k}'] = float(np.mean([len(set(a_) & set(b_)) / k for a_, b_ in zip(hit, best)]))
    share = np.sort(energy_e[va] / energy_e[va].sum(1, keepdims=True), axis=1)[:, ::-1].mean(0)
    stats['energy_share_sorted'] = [round(float(v), 4) for v in share]
    stats['router_logit_max'] = float(np.abs(x @ router.T).max())
    return shared, groups, router, stats

def tensors_for(args, layer, reader, x, rng):
    wg, wu, wd = weights(reader, layer)
    kept = f'{args.splits}/{layer}.npz' if args.splits else ''
    if kept and os.path.exists(kept):                         # the same split again, for another number of experts used
        z = np.load(kept)
        shared, groups, router, stats, biggest = z['shared'], z['groups'], z['router'], json.loads(str(z['stats'])), float(z['biggest'])
    else:
        shared, groups, router, stats = split(args, layer, wg, wu, wd, x, rng)
        biggest = float(np.abs(x @ router.T).max()) if x is not None else float(np.abs(router).sum(1).max() * 100)
        if kept:
            os.makedirs(args.splits, exist_ok=True)
            np.savez(kept, shared=shared, groups=groups, router=router, stats=json.dumps(stats), biggest=biggest)
    router = router * np.float32(LOGIT_SIZE / max(biggest, 1e-12))
    f16 = lambda a: np.ascontiguousarray(a, dtype=np.float16)
    out = {
        f'blk.{layer}.ffn_gate_inp.weight': np.ascontiguousarray(router, dtype=np.float32),
        f'blk.{layer}.ffn_gate_exps.weight': f16(wg[groups]),                                   # experts × size × n_embd
        f'blk.{layer}.ffn_up_exps.weight': f16(wu[groups]),
        f'blk.{layer}.ffn_down_exps.weight': f16(np.transpose(wd[:, groups], (1, 0, 2)) * args.used),   # experts × n_embd × size
        f'blk.{layer}.ffn_gate_inp_shexp.weight': np.zeros(wg.shape[1], np.float32),
        f'blk.{layer}.ffn_gate_shexp.weight': f16(wg[shared]),
        f'blk.{layer}.ffn_up_shexp.weight': f16(wu[shared]),
        f'blk.{layer}.ffn_down_shexp.weight': f16(wd[:, shared] * 2.0),
    }
    return out, stats

def acts(prefix, layer, n_embd, limit):
    if not prefix:
        return None
    x = np.fromfile(f'{prefix}.{layer}.f16', np.float16).reshape(-1, n_embd)
    if limit and x.shape[0] > limit:
        x = x[np.linspace(0, x.shape[0] - 1, limit).astype(np.int64)]
    return x.astype(np.float32)

def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument('--dense', required=True, help='the dense GGUF, best in F16 or BF16')
    p.add_argument('--out', help='the mixture GGUF to write (F16 for the new tensors); quantize it with llama-quantize')
    p.add_argument('--acts', help='prefix of the files of llama-actdump; needed for --partition coact')
    p.add_argument('--experts', type=int, default=8)
    p.add_argument('--used', type=int, default=2, help='experts evaluated per token')
    p.add_argument('--shared', type=int, default=1024, help='neurons that are always evaluated')
    p.add_argument('--partition', choices=('coact', 'random', 'order'), default='coact')
    p.add_argument('--tokens', type=int, default=12000, help='at most this many tokens of the activations per layer')
    p.add_argument('--cluster-tokens', type=int, default=3000)
    p.add_argument('--ridge', type=float, default=1e-2)
    p.add_argument('--splits', help='a folder that keeps the split and the router of every layer; if it has them, they are used again')
    p.add_argument('--keep-mtp', action='store_true', help='not supported yet: the extra block that predicts further tokens is dropped')
    p.add_argument('--analyze', action='store_true', help='write no GGUF, only the report')
    p.add_argument('--layers', default='', help='for --analyze: only these layers, e.g. 0,8,16,31')
    p.add_argument('--report', help='where to write the numbers (JSON)')
    p.add_argument('--seed', type=int, default=1)
    args = p.parse_args()
    reader = GGUFReader(args.dense)
    arch = reader.fields['general.architecture'].contents()
    if arch != ARCH_IN:
        sys.exit(f'{args.dense}: architecture {arch}, and this script converts {ARCH_IN}')
    get = lambda key: reader.fields[f'{ARCH_IN}.{key}'].contents()
    n_embd, n_ff, n_all = get('embedding_length'), get('feed_forward_length'), get('block_count')
    n_mtp = get('nextn_predict_layers') if f'{ARCH_IN}.nextn_predict_layers' in reader.fields else 0
    n_layer = n_all - n_mtp
    if (n_ff - args.shared) % args.experts or not 1 <= args.used <= args.experts or args.shared < 1:
        sys.exit(f'{n_ff} neurons cannot be split into {args.shared} shared and {args.experts} equal experts, or --used is out of range')
    if args.partition == 'coact' and not args.acts:
        sys.exit('--partition coact needs --acts')
    size = (n_ff - args.shared) // args.experts
    active = args.shared + args.used * size
    print(f'{n_layer} layers, {n_ff} neurons each: {args.shared} shared + {args.experts} experts of {size}, {args.used} used -> {active} of {n_ff} neurons per token ({100 * active / n_ff:.0f} %)', flush=True)
    rng = np.random.default_rng(args.seed)
    report = {'settings': {k: v for k, v in vars(args).items() if k not in ('out', 'report')}, 'neurons_active': active, 'neurons': n_ff, 'layers': {}}
    layers = list(range(n_layer))
    if args.analyze:
        if args.layers:
            layers = [int(v) for v in args.layers.split(',')]
        for layer in layers:
            began = time.time()
            wg, wu, wd = weights(reader, layer)
            _, _, _, stats = split(args, layer, wg, wu, wd, acts(args.acts, layer, n_embd, args.tokens), rng)
            report['layers'][layer] = stats
            print(f'layer {layer:2d}  ' + '  '.join(f'{k}={v:.3f}' for k, v in stats.items() if isinstance(v, float)) + f'  ({time.time() - began:.0f} s)', flush=True)
    else:
        if not args.out:
            sys.exit('--out or --analyze')
        writer = GGUFWriter(args.out, ARCH_OUT)
        for field in reader.fields.values():
            name = field.name
            if name.startswith('GGUF.') or name == 'general.architecture' or name.startswith('quantize.') or name == f'{ARCH_IN}.nextn_predict_layers':
                continue
            value, kind = field.contents(), field.types[0]
            sub = field.types[-1] if kind == GGUFValueType.ARRAY else None
            if name == f'{ARCH_IN}.block_count':
                value = n_layer
            if name == f'{ARCH_IN}.attention.recurrent_layers':
                value = value[:n_layer]
            if name == 'general.name':
                value = f'{value} MoE {args.experts}x{size}+{args.shared} top-{args.used}'
            writer.add_key_value(name.replace(ARCH_IN + '.', ARCH_OUT + '.', 1) if name.startswith(ARCH_IN + '.') else name, value, kind, sub_type=sub)
        writer.add_uint32(f'{ARCH_OUT}.expert_count', args.experts)
        writer.add_uint32(f'{ARCH_OUT}.expert_used_count', args.used)
        writer.add_uint32(f'{ARCH_OUT}.expert_feed_forward_length', size)
        writer.add_uint32(f'{ARCH_OUT}.expert_shared_feed_forward_length', args.shared)
        shapes = {'ffn_gate_inp.weight': ((args.experts, n_embd), np.float32), 'ffn_gate_exps.weight': ((args.experts, size, n_embd), np.float16),
                  'ffn_up_exps.weight': ((args.experts, size, n_embd), np.float16), 'ffn_down_exps.weight': ((args.experts, n_embd, size), np.float16),
                  'ffn_gate_inp_shexp.weight': ((n_embd,), np.float32), 'ffn_gate_shexp.weight': ((args.shared, n_embd), np.float16),
                  'ffn_up_shexp.weight': ((args.shared, n_embd), np.float16), 'ffn_down_shexp.weight': ((n_embd, args.shared), np.float16)}
        plan = []          # in the order of the file: a tensor of the dense file, or a layer whose new tensors come here
        done = set()
        for t in reader.tensors:
            parts = t.name.split('.')
            layer = int(parts[1]) if parts[0] == 'blk' else -1
            if layer >= n_layer:
                continue                                   # the block that predicts further tokens
            if layer >= 0 and parts[2] in ('ffn_gate', 'ffn_up', 'ffn_down'):
                if layer not in done:
                    done.add(layer)
                    plan.append(('layer', layer))
                    for kind, (shape, dtype) in shapes.items():
                        writer.add_tensor_info(f'blk.{layer}.{kind}', shape, np.dtype(dtype), int(np.prod(shape)) * np.dtype(dtype).itemsize)
                continue
            plan.append(('copy', t))
            writer.add_tensor_info(t.name, t.data.shape, t.data.dtype, t.data.nbytes, t.tensor_type)
        writer.write_header_to_file()
        writer.write_kv_data_to_file()
        writer.write_ti_data_to_file()
        for what, item in plan:
            if what == 'copy':
                writer.write_tensor_data(item.data)
                continue
            began = time.time()
            new, stats = tensors_for(args, item, reader, None if args.partition != 'coact' or (args.splits and os.path.exists(f'{args.splits}/{item}.npz')) else acts(args.acts, item, n_embd, args.tokens), rng)
            for kind in shapes:
                writer.write_tensor_data(new[f'blk.{item}.{kind}'])
            report['layers'][item] = stats
            print(f'layer {item:2d}  ' + '  '.join(f'{k}={v:.3f}' for k, v in stats.items() if isinstance(v, float)) + f'  ({time.time() - began:.0f} s)', flush=True)
        writer.close()
        print('wrote', args.out, f'{os.path.getsize(args.out) / 1e9:.2f} GB')
    if args.report:
        json.dump(report, open(args.report, 'w'), indent=1)

if __name__ == '__main__':
    main()
