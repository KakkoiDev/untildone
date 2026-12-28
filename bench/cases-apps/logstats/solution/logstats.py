import sys,re,collections
c=collections.Counter(re.search(r'" (\d{3}) ',l)[1] for l in open(sys.argv[1]))
for k,n in c.most_common(): print(k,n)
