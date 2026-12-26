import json
print(*[t['task'] for t in json.load(open('todo.json')) if not t['done']], sep='\n')
