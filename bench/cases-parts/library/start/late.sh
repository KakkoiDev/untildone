rm -f late.db
lib() { echo "> $*"; python3 library.py late.db "$@" || echo "exit $?"; }
lib add-book "Dune" "Frank Herbert" 2
lib add-book "Heidi" "Johanna Spyri" 1
lib add-book "Matilda" "Roald Dahl" 1
lib add-member tom
lib add-member mia
lib lend 3 tom 2026-03-01
lib lend 1 tom 2026-03-01
lib lend 1 mia 2026-03-01
lib lend 2 mia 2026-02-20
lib late 2026-03-06
lib late 2026-03-15
lib late 2026-03-16
lib return 1 tom 2026-03-16
lib late 2026-03-20
