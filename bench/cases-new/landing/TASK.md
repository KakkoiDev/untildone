Write landing.blood in the Blood programming language: `blood run landing.blood -- FILE` prints a landing page as one HTML document. FILE has one `key: value` on each line: `name`, `tagline`, `button` and `link` once each, and `feature` any number of times. The lines can come in any order.
The page begins with `<!doctype html>`. The name is its title and the text of its only h1, the tagline is a paragraph, the features are the items of one list in their order, and the button is an `<a>` that leads to the link. It has a `<style>` and a meta viewport, so that it looks good on a phone too.
site.txt is an example. Save the page for site.txt in index.html.
Blood is a new programming language; the commands `blood guide` and `blood guide std` print how to write it.
