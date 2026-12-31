import csv, os, sys
from collections import defaultdict


def cents(t):
    a, b = t.split('.')
    return int(a) * 100 + int(b)


def money(c):
    return f'{c // 100}.{c % 100:02d}'


def main():
    folder, command, *rest = sys.argv[1:]
    read = lambda n: list(csv.DictReader(open(os.path.join(folder, n))))
    products = {r['code']: (r['name'], cents(r['price'])) for r in read('products.csv')}
    left = {r['code']: int(r['stock']) for r in read('products.csv')}
    off = {r['name']: int(r['discount']) for r in read('customers.csv')}
    orders = []
    for line in open(os.path.join(folder, 'orders.txt')):
        w = line.split()
        if not w:
            continue
        if w[0] == 'order':
            orders.append((w[1], w[2], w[3], []))
        else:
            orders[-1][3].append((w[0], int(w[1])))
    good, problems = [], []
    for number, who, date, lines in orders:
        unknown = [c for c, _ in lines if c not in products]
        short = [c for c, n in lines if c in products and n > left[c]]
        if unknown:
            problems.append(f'{number} unknown {unknown[0]}')
        elif short:
            problems.append(f'{number} short {short[0]}')
        else:
            for c, n in lines:
                left[c] -= n
            sub = sum(products[c][1] * n for c, n in lines)
            disc = (sub * off.get(who, 0) + 50) // 100
            good.append((number, who, date, lines, sub, disc))
    if command == 'stock':
        for c in sorted(products):
            print(c, left[c], products[c][0])
    elif command == 'invoice':
        for number, who, date, lines, sub, disc in good:
            if number == rest[0]:
                print(f'Invoice {number} for {who}')
                for c, n in lines:
                    print(f'{n} x {products[c][0]} = {money(products[c][1] * n)}')
                print('Subtotal', money(sub))
                print('Discount', money(disc))
                print('Total', money(sub - disc))
                break
        else:
            print('No invoice', rest[0])
    elif command in ('customers', 'months'):
        by = defaultdict(lambda: [0, 0])
        for number, who, date, lines, sub, disc in good:
            e = by[who if command == 'customers' else date[:7]]
            e[0] += 1
            e[1] += sub - disc
        order = (lambda i: (-i[1][1], i[0])) if command == 'customers' else (lambda i: i[0])
        for k, (n, t) in sorted(by.items(), key=order):
            print(k, n, money(t))
    elif command == 'best':
        sold = defaultdict(int)
        for g in good:
            for c, n in g[3]:
                sold[c] += n
        for c, n in sorted(((c, n) for c, n in sold.items() if n), key=lambda i: (-i[1], i[0]))[:int(rest[0])]:
            print(n, products[c][0])
    elif command == 'problems':
        print(*problems, sep='\n', end='\n' if problems else '')


main()
