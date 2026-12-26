# Make a small web page

## Steps
- [ ] Create index.html with the title Tea Shop and a heading
  check: `grep -qi '<title>.*Tea Shop.*</title>' index.html && grep -qi '<h1' index.html`
- [ ] Create style.css that sets a background color for body, and link it from index.html
  check: `grep -q 'body' style.css && grep -qi background style.css && grep -q style.css index.html`
- [ ] Add a list with three kinds of tea to index.html
  check: `test $(grep -oi '<li' index.html | wc -l) -ge 3 && grep -qi 'Tea Shop' index.html`
