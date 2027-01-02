"""The newest running project: one line for each thing that decided something, from minute M on."""
import glob,json,os,sys,time
d=sorted(glob.glob(os.path.expanduser('~/Library/Caches/untildone/*/*/project')),key=lambda p:os.path.getmtime(p+'/.untildone/journal.jsonl') if os.path.exists(p+'/.untildone/journal.jsonl') else 0)[-1]
J=[json.loads(l) for l in open(d+'/.untildone/journal.jsonl')]; t0=J[0]['t']; since=float(sys.argv[1]) if len(sys.argv)>1 else 0
print(d,'now',round((time.time()-t0)/60,1),'min')
s=json.load(open(d+'/.untildone/state.json')); print([(x['id'],x['status'],x['turns']) for x in s['steps']])
for e in J:
    m=(e['t']-t0)/60
    if m>=since and e['event'] in('turn','straight_to_file','step_done','attempt_over','no_action','start_clean','settled','rule_tried','end','third_judge','case_open','regressed'): print(round(m,1),e.get('step',''),e['event'],e.get('path',''),(e.get('call','') or str(e.get('rule','')))[:80].replace('\n',' '),e.get('check',''),e.get('stands',''),e.get('problem',''),e.get('why','')[:80])
