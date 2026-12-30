Build a program that makes a small website from text files. `python3 site.py SOURCE TARGET` reads the folder SOURCE and writes the pages into the folder TARGET, which it makes when it is not there. Give each part a file of its own: reading the posts, turning their text into HTML, and writing the pages.

SOURCE has the file template.html and a folder posts with files that end in `.md`. A post begins with the lines `title: TEXT`, `date: YYYY-MM-DD` and `tags: WORD, WORD` in any order; the line with tags may be missing. An empty line ends this part, and the rest is the text.

How the text becomes HTML:
- Blocks are separated by one or more empty lines. A block of one line that begins with `# ` becomes `<h2>...</h2>`, with `## ` it becomes `<h3>...</h3>`.
- A block in which each line begins with `- ` becomes `<ul>`, then `<li>...</li>` for each line, then `</ul>`, each on a line of its own.
- A block that begins with a line of three backticks and ends with such a line is code: `<pre>`, then the lines between them as they are, then `</pre>`, each on a line of its own. Code has no empty lines in it.
- Every other block becomes `<p>...</p>`, with its lines joined by one space.
- Everywhere in the text and in titles, `&`, `<` and `>` become `&amp;`, `&lt;` and `&gt;`.
- In headings, lists and paragraphs, but not in code and not in titles, `**text**` becomes `<strong>text</strong>`, `*text*` becomes `<em>text</em>`, a text between two backticks becomes `<code>text</code>` with nothing in it changed but `&`, `<` and `>`, and `[text](address)` becomes `<a href="address">text</a>`.

The pages, each of them template.html with `{{title}}` replaced by the title of the page and `{{content}}` by its content:
- For each post NAME.md the page NAME.html. Its title is the title of the post. Its content is `<h1>TITLE</h1>`, then `<p class="date">DATE</p>`, then the blocks of the text, then, when it has tags, `<p class="tags">` with a link `<a href="tag-WORD.html">WORD</a>` for each tag in the order of the post, separated by one space, and `</p>`. Each of these begins on a new line.
- index.html with the title `All posts`. Its content is `<h1>All posts</h1>`, then `<ul>`, for each post the line `<li>DATE <a href="NAME.html">TITLE</a></li>`, then `</ul>`. The newest post comes first, posts of the same date by NAME.
- For each tag the page tag-WORD.html with the title `Posts about WORD`, made like index.html, with only the posts that have the tag.

The folder source is an example, and the folder expected has the pages that `python3 site.py source out` writes into the folder out for it.
