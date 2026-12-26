# Write a small handbook

## Steps
- [ ] Write docs/install.md that explains how to install Python
  check: `test $(wc -w < docs/install.md) -ge 20 && grep -qi python docs/install.md`
- [ ] Write docs/usage.md that explains how to run a Python script
  check: `test $(wc -w < docs/usage.md) -ge 20 && grep -qi run docs/usage.md`
- [ ] Write docs/faq.md with three questions and answers about Python
  check: `test $(grep -c '?' docs/faq.md) -ge 3`
- [ ] Write docs/index.md with links to the three other files in docs
  check: `grep -q install.md docs/index.md && grep -q usage.md docs/index.md && grep -q faq.md docs/index.md`
