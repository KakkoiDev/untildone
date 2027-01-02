"""groups-table.py FILE...: one line for each run of groups-sweep.sh."""
import glob,json,os,subprocess,sys
B=os.path.expanduser('~/.local/share/untildone-bench'); V={0:'SUCCESS',4:'UNPROVEN',5:'FAILED',2:'FAILED',3:'could not run',130:'stopped'}
for f in sys.argv[1:]:
    r=[json.loads(l) for l in open(f)]; r=[x for x in r if x.get('case') and not x.get('broken')]
    if not r: print(os.path.basename(f),'no result'); continue
    r=r[-1]; name=os.path.basename(f)[:-6]; w=f"{B}/groups-work/{name.split('-',1)[1]}"
    p=[os.path.dirname(x) for x in glob.glob(w+'/**/.untildone',recursive=True)]
    m={}
    if p:
        o=subprocess.run(['python3',os.environ.get('SRC','/Users/kakkoidev/Code/untildone')+'/bench/overthinking.py','--json',p[0]],capture_output=True,text=True).stdout
        try: m=json.loads(o); m=m[0] if isinstance(m,list) else m
        except ValueError: m={}
    print(f"{name:34} {'RIGHT' if r['passed'] else 'wrong':6} {V.get(r['exit'],r['exit']):9} {r['seconds']/60:5.1f} min  turns {r.get('turns','?')}  {'FALSE SUCCESS' if r['exit']==0 and not r['passed'] else ''} "+' '.join(f'{k} {v}' for k,v in m.items() if k in('changes','idle','again','in_a_row','row')),flush=True)
