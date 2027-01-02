#!/bin/bash
# rule-ab.sh VERSION RULE FIRST LAST: the short project from zero with core + act, by turns with RULE and without it
B=~/.local/share/untildone-bench; V=$1 RULE=$2; cd /Users/kakkoidev/Code/untildone; mkdir -p runs/groups
ACT=$(grep -o '{"act", "[^"]*", strings.Fields("[^"]*")' ${SRC:-/Users/kakkoidev/Code/untildone}/internal/worker/groups.go | sed 's/.*Fields("//; s/")//')
echo " $ACT " | grep -q " $RULE " || { echo "$RULE is not in act"; exit 1; }
for n in $(seq $3 $4); do for s in act-with-$RULE act-without-$RULE; do
  if [ $s = act-with-$RULE ]; then W=all,+act; else W=all$(for r in $ACT; do [ $r = $RULE ] || printf ',+%s' $r; done); fi
  O=runs/groups/hours-$V-$s-$n.jsonl; [ -s $O ] && grep -q '"case"' $O && continue
  UNTILDONE_WITHOUT=$W caffeinate -i $B/untildone-$V bench run bench/cases-short/hours --model flint-1.1 --runs 1 --hours 0.5 --url http://127.0.0.1:8099/v1 --out $O --work $B/groups-work/$V-$s-$n -- --ctx 32768 --think on > $B/logs/rule-ab.log 2>&1
  grep -q '"case"' $O || { echo "no result for $s:"; tail -5 $B/logs/rule-ab.log; exit 1; }
  python3 $B/groups-table.py $O
done; done
