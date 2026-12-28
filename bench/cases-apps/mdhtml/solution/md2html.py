import re,sys
b=lambda t: re.sub(r"\*\*(.+?)\*\*",r"<strong>\1</strong>",t)
for part in re.split(r"\n\s*\n",open(sys.argv[1]).read().strip()):
    if m:=re.match(r"(#+) (.*)",part): n=len(m[1]); print(f"<h{n}>{b(m[2])}</h{n}>")
    elif part.startswith("- "): print("<ul>"+"".join(f"<li>{b(l[2:])}</li>" for l in part.split("\n"))+"</ul>")
    else: print(f"<p>{b(part)}</p>")
