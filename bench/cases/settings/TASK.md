# Change the settings of a program

## Steps
- [ ] Change color to green in app.ini and keep the other settings
  check: `grep -q 'green' app.ini && grep -q 'size = 10' app.ini && ! grep -q blue app.ini`
- [ ] Remove the debug line from app.ini
  check: `! grep -q debug app.ini && grep -q 'size = 10' app.ini`
- [ ] Write read.py that reads app.ini and prints the color
  check: `python3 read.py | grep -q green`
