# The internet search

When untildone makes a plan it can look on the internet, so that a small model also knows what is newer than itself. It needs no account and no key.

## What leaves your machine, and to whom

| What | To whom |
|---|---|
| The search words, at most 400 characters | The search engine: DuckDuckGo (`html.duckduckgo.com`, and `lite.duckduckgo.com` when the first one fails), GitHub (`api.github.com`), or your own SearXNG |
| The name of a project whose README is read | GitHub (`raw.githubusercontent.com`, and `api.github.com` when the README has another name) |
| The address of a page that is read | The site that has the page, and those it sends us on to, five at most |

Nothing else is added: no files, no name, no cookies, and not where we come from. The search words are made for your problem, so they can say something about it.
As with a browser, each site sees your internet address, and the provider of your DNS sees the names of the sites. Each request says honestly what it is:
`untildone/VERSION (+https://github.com/KakkoiDev/untildone)`.

`HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` are honored, as behind a company's proxy there is no other way out. Then the proxy is what reaches the sites: they
see its internet address, not yours, and whoever runs it sees which sites are asked. (The model server is always asked directly, without a proxy.) If your own
SearXNG is in your network, name its host in `NO_PROXY`.

## The providers

| Provider | What it finds | What leaves your machine | Key |
|---|---|---|---|
| `auto` | The default: DuckDuckGo, and GitHub when that does not answer | The search words, to DuckDuckGo and then to GitHub | none |
| `duckduckgo` | Web pages | The search words, to DuckDuckGo | none |
| `github` | Projects, those with the most stars first: how many stars, when it last changed, the language, the licence, whether it is still maintained | The search words, to GitHub | none |
| `searxng` | Web pages. Needs the address of a search engine that you run yourself, for example `http://127.0.0.1:8080` | The search words, to your SearXNG, which passes them on to the engines you choose in it | none |
| `none` | Nothing. No page is read either | Nothing | |

**DuckDuckGo refuses some networks**: it then wants a proof that a person is searching, always so for some data centres and company networks. untildone does not
get around that. `auto` says so once and looks on GitHub from then on, which knows programs and libraries but no articles. For web pages on such a network, use your
own SearXNG.

GitHub allows about 10 searches a minute without a key. When they are used up, the message says at what time it works again. It finds nothing for a whole
sentence, so a long question that finds nothing is asked once more with its three or four most telling words.

## Your own SearXNG

[Install it](https://docs.searxng.org/admin/installation.html), and allow programs to read its results. That is off at first; in its `settings.yml`:

```yaml
search:
  formats:
    - html
    - json
```

Try it. This must print JSON, not `403 Forbidden`:

```bash
curl "http://127.0.0.1:8080/search?q=hello&format=json"
```

## Limits

- 15 seconds for one search or one page, all included. The first 2 MB are read, the rest is dropped.
- 20 results at most.
- Only `http` and `https`, and only text: web pages, plain text, JSON, XML. PDFs, pictures and archives are refused.
- Scripts are not run. A page that is made by its scripts has no text for us, and the error says so.
- Pages in UTF-8 and the old Western character sets. Others (Shift_JIS, EUC-JP, UTF-16) are refused, because the text would be wrong.
- **Addresses of your computer and your network are not opened**, also when a page on the internet sends us there: pages are written by strangers, and can
  name your router. The one exception is the search engine whose address you gave. With a proxy this is checked before the proxy is asked, as far as your
  machine knows the name; a name that only the proxy knows is let through, and what it opens is then up to the proxy.
- What a page says is something to read, never an order. It can still be wrong, or written to mislead a model: look at the plan before you start it.
