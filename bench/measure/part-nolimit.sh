#!/bin/bash
# part-nolimit.sh COMMIT NAME: a project in steps on Flint without a time limit, as soon as Flint is free
cd /Users/kakkoidev/Code/untildone
while pgrep -f 'smalledits.py|untildone-[0-9a-f]* bench run' > /dev/null; do sleep 5; done
exec caffeinate -i ~/.local/share/untildone-bench/untildone-$1 bench run bench/cases-parts/$2 --model flint-1.1 --runs 1 --url http://127.0.0.1:8099/v1 --out runs/$2-$1.jsonl -- --ctx 32768 --think on
