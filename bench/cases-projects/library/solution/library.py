import csv, sqlite3, sys
from datetime import date, timedelta


def number(text):
    """An old file has columns without a type, and there the text '1' is not the number 1."""
    return int(text) if text.isascii() and text.isdigit() else text


def stop(m):
    print('error:', m)
    sys.exit(1)


def main():
    db = sqlite3.connect(sys.argv[1])
    db.executescript('''CREATE TABLE IF NOT EXISTS books(id INTEGER PRIMARY KEY, title TEXT, author TEXT, copies INTEGER);
    CREATE TABLE IF NOT EXISTS members(id INTEGER PRIMARY KEY, name TEXT);
    CREATE TABLE IF NOT EXISTS loans(id INTEGER PRIMARY KEY, book INTEGER, member INTEGER, lent TEXT, due TEXT, back TEXT);''')
    c, *a = sys.argv[2:]
    one = lambda q, *v: db.execute(q, v).fetchone()
    member = lambda n: one('SELECT id FROM members WHERE name = ?', n)
    left = lambda b: one('SELECT copies - (SELECT count(*) FROM loans WHERE book = books.id AND back IS NULL) FROM books WHERE id = ?', b)[0]
    days = lambda x, y: (date.fromisoformat(x) - date.fromisoformat(y)).days
    if c == 'add-book':
        print('book', db.execute('INSERT INTO books(title, author, copies) VALUES (?, ?, ?)', (a[0], a[1], int(a[2]))).lastrowid)
    elif c == 'add-member':
        if member(a[0]):
            stop(f'{a[0]} is a member already')
        print('member', db.execute('INSERT INTO members(name) VALUES (?)', (a[0],)).lastrowid)
    elif c == 'lend':
        b, n, d = number(a[0]), a[1], a[2]
        m = member(n)
        if not one('SELECT 1 FROM books WHERE id = ?', b):
            stop(f'no book {b}')
        if not m:
            stop(f'no member {n}')
        if one('SELECT 1 FROM loans WHERE book = ? AND member = ? AND back IS NULL', b, m[0]):
            stop(f'{n} has this book')
        if one('SELECT count(*) FROM loans WHERE member = ? AND back IS NULL', m[0])[0] >= 3:
            stop(f'{n} has 3 books')
        if left(b) < 1:
            stop('no copy left')
        due = (date.fromisoformat(d) + timedelta(14)).isoformat()
        db.execute('INSERT INTO loans(book, member, lent, due) VALUES (?, ?, ?, ?)', (int(b), m[0], d, due))
        print('due', due)
    elif c == 'return':
        b, n, d = number(a[0]), a[1], a[2]
        m = member(n)
        l = m and one('SELECT id, due FROM loans WHERE book = ? AND member = ? AND back IS NULL', b, m[0])
        if not l:
            stop('not lent')
        db.execute('UPDATE loans SET back = ? WHERE id = ?', (d, l[0]))
        late = days(d, l[1])
        print(f'returned {late} days late, fee {late * 20 // 100}.{late * 20 % 100:02d}' if late > 0 else 'returned')
    elif c == 'search':
        low = lambda s: ''.join(chr(ord(x) + 32) if 'A' <= x <= 'Z' else x for x in s)
        for i, t, w, n in db.execute('SELECT id, title, author, copies FROM books ORDER BY title, id').fetchall():
            if low(a[0]) in low(t) or low(a[0]) in low(w):
                print(f'{i} {t} by {w}, {left(i)} of {n} left')
    elif c == 'late':
        rows = [(-days(a[0], due), n, t) for due, n, t in db.execute('SELECT due, name, title FROM loans JOIN members m ON m.id = member JOIN books b ON b.id = book WHERE back IS NULL AND due < ?', a)]
        for d, n, t in sorted(rows):
            print(f'{-d} {n}: {t}')
    elif c == 'history':
        m = member(a[0]) or stop(f'no member {a[0]}')
        for r in db.execute("SELECT lent, coalesce(back, '-'), title FROM loans JOIN books b ON b.id = book WHERE member = ? ORDER BY lent, loans.id", m):
            print(*r)
    elif c == 'top':
        for r in db.execute('SELECT count(*) n, title FROM loans JOIN books b ON b.id = book GROUP BY b.id ORDER BY n DESC, title LIMIT ?', (int(a[0]),)):
            print(*r)
    elif c == 'import':
        n = 0
        rd = csv.reader(open(a[0], newline=''))
        next(rd)
        for r in rd:
            if len(r) != 3 or not r[0] or not r[1] or not (r[2].isascii() and r[2].isdigit() and int(r[2]) > 0):
                db.rollback()
                stop(f'line {rd.line_num}')
            db.execute('INSERT INTO books(title, author, copies) VALUES (?, ?, ?)', (r[0], r[1], int(r[2])))
            n += 1
        print('added', n)
    db.commit()


main()
