import subprocess,json,os
p=subprocess.Popen(["blood","lsp"],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL)
def s(o): b=json.dumps(o).encode(); p.stdin.write(b"Content-Length: %d\r\n\r\n"%len(b)+b); p.stdin.flush()
s({"jsonrpc":"2.0","id":1,"method":"initialize","params":{"processId":None,"rootUri":"file://"+os.getcwd(),"capabilities":{}}})
n=0
while 1:
    l=p.stdout.readline()
    if l.startswith(b"Content-Length"): n=int(l.split(b":")[1])
    if l==b"\r\n": break
print(json.dumps(json.loads(p.stdout.read(n))["result"]["capabilities"])[:1800]); p.kill()
