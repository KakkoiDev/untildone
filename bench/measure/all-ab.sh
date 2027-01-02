#!/bin/bash
# all-ab.sh VERSION RULE FIRST LAST [WAITPID]: the short project from zero with ALL rules, by turns with RULE and without it
B=~/.local/share/untildone-bench; V=$1 RULE=$2; cd /Users/kakkoidev/Code/untildone; mkdir -p runs/groups
[ -n "$5" ] && while kill -0 $5 2>/dev/null; do sleep 3; done
for n in $(seq $3 $4); do for s in all-with-$RULE all-without-$RULE; do
  if [ $s = all-with-$RULE ]; then W=; else W=$RULE; fi
  O=runs/groups/hours-$V-$s-$n.jsonl; [ -s $O ] && grep -q '"case"' $O && continue
  UNTILDONE_WITHOUT=$W caffeinate -i $B/untildone-$V bench run bench/cases-short/hours --model flint-1.1 --runs 1 --hours 0.5 --url http://127.0.0.1:8099/v1 --out $O --work $B/groups-work/$V-$s-$n -- --ctx 32768 --think on > $B/logs/all-ab.log 2>&1
  grep -q '"case"' $O || { echo "no result for $s:"; tail -5 $B/logs/all-ab.log; exit 1; }
  python3 $B/groups-table.py $O
done; done
