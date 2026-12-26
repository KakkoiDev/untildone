import csv
print(max(csv.DictReader(open('people.csv')), key=lambda r: int(r['age']))['name'])
