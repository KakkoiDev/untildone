"""Reads a page as a browser does and compares it with the file it was made from: page.py PAGE FILE"""
import sys
from html.parser import HTMLParser

EMPTY = {"meta", "link", "br", "img", "hr", "input"}


class Page(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.open, self.texts, self.links, self.viewport, self.lists = [], {}, [], False, 0

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        self.texts.setdefault(tag, []).append("")
        self.viewport |= tag == "meta" and attrs.get("name") == "viewport"
        self.lists += tag in ("ul", "ol")
        if tag == "a":
            self.links.append(attrs.get("href"))
        if tag not in EMPTY:
            self.open.append(tag)

    def handle_endtag(self, tag):
        if tag in self.open:
            while self.open.pop() != tag:
                pass

    def handle_data(self, data):
        for tag in set(self.open):
            self.texts[tag][-1] += data


text = open(sys.argv[1], encoding="utf-8").read()
page, site = Page(), {}
page.feed(text)
for line in open(sys.argv[2], encoding="utf-8").read().splitlines():
    key, _, value = line.partition(": ")
    site.setdefault(key, []).append(value)
got = {tag: [" ".join(t.split()) for t in all_] for tag, all_ in page.texts.items()}
wrong = []
if not text.lstrip().lower().startswith("<!doctype html>"):
    wrong.append("it does not begin with <!doctype html>")
for name, is_so in (("title", got.get("title") == site["name"]), ("h1", got.get("h1") == site["name"]), ("tagline", site["tagline"][0] in got.get("p", [])),
                    ("features", got.get("li") == site["feature"] and page.lists == 1), ("button", (site["link"][0], site["button"][0]) in zip(page.links, got.get("a", []))),
                    ("style", bool("".join(got.get("style", [])))), ("viewport", page.viewport)):
    if not is_so:
        wrong.append(f"{name} is not right: {got.get({'features': 'li', 'button': 'a', 'tagline': 'p'}.get(name, name))}")
sys.exit("; ".join(wrong) or 0)
