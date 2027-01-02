"""thoughts.py FOLDER...: of each run below: how long its thoughts were and what came of them"""
import json,os,sys,glob,statistics as st
for d in sys.argv[1:]:
    for j in [os.path.join(r,f) for r,_,fs in os.walk(os.path.expanduser(d)) for f in fs if f=='transcript.jsonl']:
        T=[]; kinds={}
        for l in open(j):
            try: e=json.loads(l)
            except ValueError: continue
            t=e.get('thinking') or e.get('reasoning') or ''
            if t: T.append((len(t.replace('I have thought enough; time to act.',''))/4,'I have thought enough' in t,t))
        if T: n=[x[0] for x in T]; print(f"{j.split('groups-work/')[-1][:60]:60} thoughts {len(T):3} median {st.median(n):5.0f} tokens, longest {max(n):5.0f}, at the limit {sum(x[1] for x in T):2}, together {sum(n):6.0f}")
