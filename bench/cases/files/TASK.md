# Set up a small project folder

## Steps
- [ ] Create notes.md with a heading and one sentence about cats
  check: `grep -qi cat notes.md`
- [ ] Create the folder data with a file data/colors.txt that lists red, green and blue, one per line
  check: `grep -q green data/colors.txt && test $(wc -l < data/colors.txt) -ge 2`
- [ ] Create a file count.txt that contains the number of lines in data/colors.txt
  check: `grep -qE '[23]' count.txt`
