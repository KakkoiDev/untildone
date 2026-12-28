import csv,json,sys
try:
    rows=list(csv.DictReader(open(sys.argv[1],newline="")))
except OSError as e:
    sys.exit(str(e))
print(json.dumps(rows))
