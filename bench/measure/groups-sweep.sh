#!/bin/bash
# groups-sweep.sh COMMIT CASE ROUND [SETTING...]: the short project once with every rule, once with the bare core, once with the core and each group.
# A setting is all, core, or groups to add to the core (act, act+sight). The limit of 30 minutes a run is for the comparison only.
B=~/.local/share/untildone-bench; V=$1 CASE=$2 R=$3; shift 3
cd /Users/kakkoidev/Code/untildone
S=("$@"); [ ${#S[@]} -gt 0 ] || S=(all core act sight slips explain persist example proof inputs rules guard)
mkdir -p runs/groups
for s in "${S[@]}"; do
  case $s in all) W=;; core) W=all;; *) W="all,+${s//+/,+}";; esac
  O=runs/groups/$(basename $CASE)-$V-$s-$R.jsonl
  [ -s $O ] && grep '"case"' $O | grep -qv '"broken"' && continue
  UNTILDONE_WITHOUT=$W caffeinate -i $B/untildone-$V bench run $CASE --model flint-1.1 --runs 1 --hours 0.5 --url http://127.0.0.1:8099/v1 --out $O --work $B/groups-work/$V-$s-$R -- --ctx 32768 --think on > $B/logs/groups-sweep.log 2>&1
  grep '"case"' $O | grep -qv '"broken"' || { echo "no result for $s:"; tail -5 $B/logs/groups-sweep.log; exit 1; }
  python3 $B/groups-table.py $O
done
