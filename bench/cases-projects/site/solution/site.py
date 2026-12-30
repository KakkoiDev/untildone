import os, re, sys


def esc(t):
    return t.replace('&', '&amp;').replace('<', '&lt;').replace('>', '&gt;')


def inline(t):
    out = []
    for i, part in enumerate(re.split(r'`([^`]+)`', esc(t))):
        if i % 2:
            out.append(f'\0{len(out)}\0' if False else f'<code>{part}</code>')
        else:
            part = re.sub(r'\[([^\]]+)\]\(([^)]+)\)', r'<a href="\2">\1</a>', part)
            part = re.sub(r'\*\*(.+?)\*\*', r'<strong>\1</strong>', part)
            out.append(re.sub(r'\*(.+?)\*', r'<em>\1</em>', part))
    return ''.join(out)


def html(text):
    out = []
    for b in re.split(r'\n\s*\n', text.strip('\n')):
        ls = b.strip('\n').split('\n')
        if not b.strip():
            continue
        if ls[0].strip() == '```' and ls[-1].strip() == '```' and len(ls) > 1:
            out += ['<pre>'] + [esc(l) for l in ls[1:-1]] + ['</pre>']
        elif len(ls) == 1 and ls[0].startswith('# '):
            out.append(f'<h2>{inline(ls[0][2:])}</h2>')
        elif len(ls) == 1 and ls[0].startswith('## '):
            out.append(f'<h3>{inline(ls[0][3:])}</h3>')
        elif all(l.startswith('- ') for l in ls):
            out += ['<ul>'] + [f'<li>{inline(l[2:])}</li>' for l in ls] + ['</ul>']
        else:
            out.append(f'<p>{inline(" ".join(ls))}</p>')
    return out


def main():
    source, target = sys.argv[1:3]
    os.makedirs(target, exist_ok=True)
    template = open(os.path.join(source, 'template.html')).read()

    def page(name, title, lines):
        t = template.replace('{{title}}', esc(title)).replace('{{content}}', '\n'.join(lines))
        open(os.path.join(target, name), 'w').write(t)
    posts = []
    for f in sorted(os.listdir(os.path.join(source, 'posts'))):
        if f.endswith('.md'):
            head, _, text = open(os.path.join(source, 'posts', f)).read().partition('\n\n')
            h = dict(l.split(': ', 1) for l in head.strip().split('\n'))
            posts.append((f[:-3], h['title'], h['date'], [t.strip() for t in h.get('tags', '').split(',') if t.strip()], text))
    for name, title, date, tags, text in posts:
        lines = [f'<h1>{esc(title)}</h1>', f'<p class="date">{date}</p>'] + html(text)
        if tags:
            lines.append('<p class="tags">' + ' '.join(f'<a href="tag-{t}.html">{t}</a>' for t in tags) + '</p>')
        page(name + '.html', title, lines)
    posts.sort(key=lambda p: p[0])
    posts.sort(key=lambda p: p[2], reverse=True)

    def listing(file, title, some):
        page(file, title, [f'<h1>{esc(title)}</h1>', '<ul>'] + [f'<li>{p[2]} <a href="{p[0]}.html">{esc(p[1])}</a></li>' for p in some] + ['</ul>'])
    listing('index.html', 'All posts', posts)
    for t in sorted({t for p in posts for t in p[3]}):
        listing(f'tag-{t}.html', f'Posts about {t}', [p for p in posts if t in p[3]])


main()
