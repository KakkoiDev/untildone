#!/bin/bash
# abc.sh VERSION FIRST LAST: the short project from zero with core + act: all of act (a), without thought-pull (b), without thinks-after-a-miss (c), by turns
B=~/.local/share/untildone-bench; V=$1; cd /Users/kakkoidev/Code/untildone; mkdir -p runs/groups
ACT=$(grep -o '{"act", "[^"]*", strings.Fields("[^"]*")' /Users/kakkoidev/.claude/jobs/6d059c9e/tmp/merge/internal/worker/groups.go | sed 's/.*Fields("//; s/")//')
but() { printf 'all'; for r in $ACT; do [ $r = $1 ] || printf ',+%s' $r; done; }
for n in $(seq $2 $3); do for s in act-all act-no-pull act-no-miss; do
  case $s in act-all) W=all,+act;; act-no-pull) W=$(but thought-pull);; act-no-miss) W=$(but thinks-after-a-miss);; esac
  O=runs/groups/hours-$V-$s-$n.jsonl; [ -s $O ] && grep -q '"case"' $O && continue
  UNTILDONE_WITHOUT=$W caffeinate -i $B/untildone-$V bench run bench/cases-short/hours --model flint-1.1 --runs 1 --hours 0.5 --url http://127.0.0.1:8099/v1 --out $O --work $B/groups-work/$V-$s-$n -- --ctx 32768 --think on > $B/logs/abc.log 2>&1
  grep -q '"case"' $O || { echo "no result for $s:"; tail -5 $B/logs/abc.log; exit 1; }
  python3 $B/groups-table.py $O
done; done
