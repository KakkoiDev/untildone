# Sort out the log files

## Steps
- [ ] Copy every .log file from the folder in to a new folder logs
  check: `test -s logs/a.log && test -s logs/b.log && test ! -e logs/c.txt`
- [ ] Write all lines that contain ERROR in the log files to errors.txt
  check: `test $(grep -c ERROR errors.txt) -eq 3`
- [ ] Write the script count_errors.sh that prints the number of lines in errors.txt
  check: `bash count_errors.sh | grep -q 3`
