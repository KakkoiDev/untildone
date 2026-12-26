# Report on the sales

## Steps
- [ ] Write total.py that reads data/sales.csv and prints the sum of the amount column
  check: `python3 total.py | grep -q 60`
- [ ] Save the output of total.py in total.txt
  check: `grep -q 60 total.txt`
- [ ] Write best.txt with the name of the item that has the largest amount
  check: `grep -qi plum best.txt && test $(wc -w < best.txt) -le 12`
