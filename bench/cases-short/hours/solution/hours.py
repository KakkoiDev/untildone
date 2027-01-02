import sys

import money
import reading
import sums

rates, work, problems = reading.read(sys.argv[1])
command = sys.argv[2]
if command == "people":
    for name, m in sorted(sums.add(work, 1).items(), key=lambda p: (-p[1], p[0])):
        print(name, sums.clock(m))
elif command == "days":
    for day, m in sorted(sums.add(work, 0).items()):
        print(day, sums.clock(m))
elif command == "cost":
    for project, cents in sorted(money.cost(work, rates).items()):
        print(project, "%d.%02d" % divmod(cents, 100))
else:
    print("\n".join(problems))
