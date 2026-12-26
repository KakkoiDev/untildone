# Back up the notes

## Steps
- [ ] Copy the .md files from notes to a new folder backup
  check: `test -s backup/a.md && test -s backup/b.md && test ! -e backup/skip.tmp`
- [ ] Write list.txt with the names of the files in backup, one per line
  check: `grep -q a.md list.txt && grep -q b.md list.txt`
- [ ] Delete notes/skip.tmp
  check: `test ! -e notes/skip.tmp && test -s notes/a.md`
