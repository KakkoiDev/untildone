"""python3 experiments/table.py runs/x/results.jsonl ...  -> a markdown table and totals per arm"""
import json
import sys
from collections import defaultdict

total = defaultdict(lambda: [0, 0, 0, 0, 0])
for path in sys.argv[1:]:
    rows = [json.loads(line) for line in open(path)]
    arms = list(dict.fromkeys(r["arm"] for r in rows))
    print(f"\n{path}\n| task | " + " | ".join(arms) + " |\n|---|" + "---|" * len(arms))
    for key in dict.fromkeys((r["task"], r["rep"]) for r in rows):
        cells = []
        for arm in arms:
            r = next((r for r in rows if (r["task"], r["rep"], r["arm"]) == (*key, arm)), None)
            cells.append(f"{'**done**' if r['done'] else r['steps']} {r['seconds']}s" if r else "")
            if r:
                t, (a, b) = total[arm], map(int, r["steps"].split("/"))
                for i, v in enumerate((r["done"], 1, a, b, r["seconds"])):
                    t[i] += v
        print(f"| {key[0]} #{key[1] + 1} | " + " | ".join(cells) + " |")
print("\n| arm | tasks finished | steps finished | total time |\n|---|---|---|---|")
for arm, (d, n, a, b, s) in total.items():
    print(f"| {arm} | {d}/{n} | {a}/{b} | {s}s |")
