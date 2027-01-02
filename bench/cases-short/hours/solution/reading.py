import csv


def read(folder):
    with open(folder + "/people.csv") as f:
        rates = {row["name"]: int(row["rate"]) for row in csv.DictReader(f)}
    work, problems = [], []
    with open(folder + "/log.txt") as f:
        for number, line in enumerate(f, 1):
            line = line.strip()
            if not line or line.startswith("#"):
                continue
            day, name, times, project = line.split(None, 3)
            if name not in rates:
                problems.append("line %d: unknown %s" % (number, name))
                continue
            start, end = [int(t[:2]) * 60 + int(t[3:]) for t in times.split("-")]
            work.append((day, name, end - start if end >= start else end - start + 1440, project))
    return rates, work, problems
