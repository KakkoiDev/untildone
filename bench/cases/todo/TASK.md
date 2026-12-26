# Work with a list of things to do

## Steps
- [ ] Write open.py that reads todo.json and prints the tasks that are not done, one per line
  check: `python3 open.py | grep -q cook && python3 open.py | grep -q shop && ! python3 open.py | grep -q wash`
- [ ] Write stats.py that prints how many tasks todo.json has
  check: `python3 stats.py | grep -qw 3`
- [ ] Write report.md with a heading and the names of the open tasks
  check: `grep -q '^#' report.md && grep -qi cook report.md && grep -qi shop report.md`
