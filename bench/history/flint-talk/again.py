"""again.py with|without N: the conversation of 2027-01-02 again, the same questions; 'with' has Flint's own message at the end of each"""
import json,sys,os,re,time,urllib.request
D=os.path.dirname(os.path.abspath(__file__)); mode,n,turns=sys.argv[1],int(sys.argv[2]),int(sys.argv[3]); old=json.load(open(D+'/2027-01-02.json')); asked=[x['content'] for x in old if x['role']=='user'][:turns]
OWN=old[3]['content'].split('\nI expect')[0].strip()
for k in range(n):
    f=f'{D}/again-{mode}-{time.strftime("%H%M%S")}.json'; m=[]
    for i,q in enumerate(asked):
        m.append({'role':'user','content':q+('\n\n'+OWN if mode=='with' else '')}); t=time.time()
        r=json.load(urllib.request.urlopen(urllib.request.Request('http://127.0.0.1:8099/v1/chat/completions',json.dumps({'model':'flint-1.1','messages':[{a:x[a] for a in('role','content')} for x in m],'max_tokens':4000,'temperature':0.7}).encode(),{'Content-Type':'application/json'}),timeout=240))
        a=r['choices'][0]['message']; th=a.get('reasoning_content') or ''; m.append({'role':'assistant','content':a['content'],'thought':th,'tokens':r['usage']['completion_tokens'],'seconds':round(time.time()-t,1)}); json.dump(m,open(f,'w'),indent=1,ensure_ascii=False)
        doubt=len(re.findall(r'\b(wait|hmm|actually|alternatively|maybe|perhaps|recount|let me re)\b',th,re.I))
        print(f'{mode:8} question {i+1}  thought {len(th):6} characters  answer {len(a["content"]):5}  tokens {r["usage"]["completion_tokens"]:5}  {m[-1]["seconds"]:5} s  doubt words {doubt}',flush=True)
