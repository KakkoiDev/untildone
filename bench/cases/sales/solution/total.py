import csv
print(sum(int(r['amount']) for r in csv.DictReader(open('data/sales.csv'))))
