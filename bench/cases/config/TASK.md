# Make a small configurable program

## Steps
- [ ] Create config.json with the keys name (value demo) and version (value 3)
  check: `python3 -c 'import json; c = json.load(open("config.json")); assert c["name"] == "demo" and int(c["version"]) >= 3'`
- [ ] Write show.py that reads config.json and prints the name and the version
  check: `python3 show.py | grep -q demo && python3 show.py | grep -q [34]`
- [ ] Change the version in config.json to 4
  check: `python3 show.py | grep -q 4`
