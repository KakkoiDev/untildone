rm -f example.json
python3 notes.py 8471 example.json 2> /dev/null &
server=$!
trap 'kill $server 2> /dev/null; rm -f example.json' EXIT
at=http://127.0.0.1:8471
curl -s --retry 20 --retry-connrefused --retry-delay 1 -o /dev/null $at/notes
ask() { curl -s -m 5 -w '%{http_code}\n' -X "$@"; }
ask GET $at/notes
ask POST $at/notes -d '{"text": "Buy tea", "tags": ["shop", "home"]}'
ask POST $at/notes -d '{"text": "Call Ben"}'
ask PATCH $at/notes/2 -d '{"done": true, "tags": ["home"]}'
ask GET "$at/notes?tag=home&done=false"
ask GET $at/tags
ask POST $at/notes -d '{"tags": []}'
ask DELETE $at/notes/1
ask GET $at/notes/1
ask GET $at/notes
