rm -f hidden.json
at=http://127.0.0.1:8472
up() { python3 notes.py 8472 hidden.json 2> /dev/null & server=$!; curl -s --retry 20 --retry-connrefused --retry-delay 1 -o /dev/null $at/notes; }
trap 'kill -9 $server 2> /dev/null; rm -f hidden.json' EXIT
ask() { curl -s -m 5 -w '%{http_code}\n' -X "$@"; }
up
ask POST $at/notes -d '{"text": "Water the PLANTS now", "tags": ["home", "big garden", "home"]}'
ask POST $at/notes -d '{"text": "plan trip"}'
ask POST $at/notes -d '{"text": "x", "tags": ["home"]}'
ask GET "$at/notes?q=plan"
ask GET "$at/notes?q=the%20plants&tag=big+garden"
ask GET "$at/notes?done=true"
ask PATCH $at/notes/2 -d '{"done": "yes"}'
ask PATCH $at/notes/2 -d '{"text": "Plan it", "id": 9}'
ask PATCH $at/notes/2 -d '{"done": true}'
ask POST $at/notes -d '{"text": "   "}'
ask POST $at/notes -d '{"text": "a", "tags": "home"}'
ask POST $at/notes -d '[1]'
ask POST $at/notes -d 'no json'
ask GET $at/other
ask PATCH $at/notes/77 -d '{"done": true}'
ask DELETE $at/notes
ask POST $at/tags -d '{}'
ask DELETE $at/notes/3
kill -9 $server; wait $server 2> /dev/null
up
ask POST $at/notes -d '{"text": "after"}'
ask GET $at/notes
ask GET $at/tags
curl -s -o /dev/null -w '%{content_type}\n' $at/notes
