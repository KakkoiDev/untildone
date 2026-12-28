import sys
r=[l.rstrip("\n").split(",") for l in sys.stdin]
w=[max(map(len,c)) for c in zip(*r)]
for x in r: print("  ".join(c.ljust(n) for c,n in zip(x,w)).rstrip())
