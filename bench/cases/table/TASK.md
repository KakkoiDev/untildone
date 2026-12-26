# Make a table of people

## Steps
- [ ] Write oldest.py that reads people.csv and prints the name of the oldest person
  check: `python3 oldest.py | grep -q Cleo && ! python3 oldest.py | grep -q Ben`
- [ ] Write people.md with a Markdown table of everyone in people.csv
  check: `test $(grep -c '|' people.md) -ge 4 && grep -q Ana people.md && grep -q 40 people.md`
- [ ] Add a person called Dan, aged 22, to people.csv
  check: `grep -q 'Dan, *22' people.csv && grep -q 'Ana,31' people.csv`
- [ ] Write names.sh that prints only the names from people.csv
  check: `bash names.sh | grep -q Ana && bash names.sh | grep -q Dan && ! bash names.sh | grep -q 31`
