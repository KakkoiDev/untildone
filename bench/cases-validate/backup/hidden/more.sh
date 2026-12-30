rm -rf s2 w2 b2
b() { python3 backup.py s2 "$@"; echo "= $?"; }
mkdir -p w2/x/y w2/none
printf 'a\000b\377' > w2/x/y/raw
printf 'same' > "w2/x/two words.txt"; printf 'same' > w2/B; printf 'same' > w2/a
b save w2
b save w2
b diff 1 2
printf 'other' > w2/B; mv w2/a w2/x/a
b save w2
b diff 2 3
b diff 3 1
b drop 2
b drop 3
b save w2
b list
b diff 1 2
b save nowhere
b list
mkdir b2; echo mine > b2/mine; echo old > b2/B
b restore 1 b2
cmp b2/x/y/raw w2/x/y/raw && cat b2/mine "b2/x/two words.txt"; echo; cat b2/B; echo
find s2/objects -type f | sed 's|.*/||' | sort
printf 'spoiled' > s2/objects/0967115f2813a3541eaef77de9d9d5773f1c0c04314b0bbfe4ff3b3b1c55b5d5
b check
rm -rf s2 w2 b2
