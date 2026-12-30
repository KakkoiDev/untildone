import hashlib, json, os, sys
store, command, *args = sys.argv[1:]
objects, book = os.path.join(store, 'objects'), os.path.join(store, 'snapshots.json')
os.makedirs(objects, exist_ok=True)
data = json.load(open(book)) if os.path.exists(book) else {'last': 0, 'all': {}}
def keep(): json.dump(data, open(book, 'w'))
def end(text): print(text); sys.exit(1)
def snap(n):
    if n not in data['all']: end(f'no snapshot {n}')
    return data['all'][n]
if command == 'save':
    folder = args[0]
    if not os.path.isdir(folder): end(f'no folder {folder}')
    files, new = {}, 0
    for root, _, names in os.walk(folder):
        for name in names:
            path = os.path.join(root, name); body = open(path, 'rb').read(); h = hashlib.sha256(body).hexdigest()
            files[os.path.relpath(path, folder)] = [h, len(body)]
            if not os.path.exists(os.path.join(objects, h)): open(os.path.join(objects, h), 'wb').write(body); new += 1
    data['last'] += 1; data['all'][str(data['last'])] = files; keep()
    print(f"snapshot {data['last']}: {len(files)} files, {new} new contents")
elif command == 'list':
    for n, files in data['all'].items(): print(f'{n}: {len(files)} files, {sum(s for _, s in files.values())} bytes')
    if not data['all']: print('nothing saved')
elif command == 'diff':
    a, b = snap(args[0]), snap(args[1]); found = False
    for path in sorted({*a, *b}):
        if path in a and path in b and a[path][0] == b[path][0]: continue
        found = True; print('+' if path not in a else '-' if path not in b else '~', path)
    if not found: print('no difference')
elif command == 'restore':
    files = snap(args[0]); os.makedirs(args[1], exist_ok=True)
    for path, (h, _) in files.items():
        to = os.path.join(args[1], path); os.makedirs(os.path.dirname(to), exist_ok=True)
        open(to, 'wb').write(open(os.path.join(objects, h), 'rb').read())
    print(f'restored {len(files)} files')
elif command == 'drop':
    files = snap(args[0]); del data['all'][args[0]]; keep()
    gone = {h for h, _ in files.values()} - {h for f in data['all'].values() for h, _ in f.values()}
    for h in gone: os.remove(os.path.join(objects, h))
    print(f'dropped {args[0]}, {len(gone)} contents removed')
elif command == 'check':
    bad = False
    for n, files in data['all'].items():
        for path in sorted(files):
            p = os.path.join(objects, files[path][0])
            if not os.path.exists(p) or hashlib.sha256(open(p, 'rb').read()).hexdigest() != files[path][0]: bad = True; print('damaged', n, path)
    if bad: sys.exit(1)
    print('all good')
