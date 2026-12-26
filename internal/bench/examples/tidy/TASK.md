# Tidy up a folder

## Steps
- [ ] Move a.txt and b.txt into a new folder texts
  check: `test -s texts/a.txt && test -s texts/b.txt && test ! -e a.txt && test ! -e b.txt`
- [ ] Write list.txt with the names of the files in texts, one per line
  check: `grep -q a.txt list.txt && grep -q b.txt list.txt`
