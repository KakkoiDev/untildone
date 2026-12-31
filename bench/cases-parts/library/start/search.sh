rm -f search.db
lib() { echo "> $*"; python3 library.py search.db "$@" || echo "exit $?"; }
lib add-book "who is there?" "Ann Bell" 1
lib add-book "Heidi" "Johanna Spyri" 3
lib add-book "Annabel" "Carl May" 2
lib add-book "Heidi" "Tomi U." 1
lib add-member tom
lib lend 2 tom 2026-03-01
lib search ann
lib search HEIDI
lib search "e?"
lib search u.
lib search xyz
lib return 2 tom 2026-03-02
lib search spyri
