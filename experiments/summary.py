"""python3 experiments/summary.py NAME=results.jsonl NAME=results.jsonl  -> one markdown table per model, one row per harness"""
import json
import statistics
import sys


def whole(pair):
    a, b = pair.split("/")
    return a == b


for arg in sys.argv[1:]:
    name, path = arg.split("=", 1)
    rows = [json.loads(line) for line in open(path)]
    print(f"\n**{name}**\n")
    print("| | Every check passing | Finished by itself, every step answered | Ended as if finished, with checks failing "
          "| Hit the time limit | Median time |\n|---|---|---|---|---|---|")
    for arm in dict.fromkeys(r["arm"] for r in rows):
        runs = [r for r in rows if r["arm"] == arm]
        n = len(runs)
        late = [r for r in runs if r["exit"] == "timeout" or (arm == "untildone" and r["exit"] == 2)]
        ended = [r for r in runs if r["exit"] in (0, 5) and whole(r["answered"])]
        false = [r for r in runs if r["exit"] == 0 and not r["done"]]
        print(f"| {arm} | {sum(r['done'] for r in runs)}/{n} | {len(ended)}/{n} | {len(false)} | {len(late)} "
              f"| {statistics.median(r['seconds'] for r in runs):.0f} s |")
