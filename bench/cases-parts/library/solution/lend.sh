rm -f lend.db
lib() { echo "> $*"; python3 library.py lend.db "$@" || echo "exit $?"; }
lib add-book "Dune" "Frank Herbert" 2
lib add-book "Heidi" "Johanna Spyri" 1
lib add-book "Ronja" "Astrid Lindgren" 1
lib add-book "Matilda" "Roald Dahl" 1
lib add-member tom
lib add-member mia
lib lend 1 tom 2026-03-20
lib lend 9 tom 2026-03-20
lib lend 9 otto 2026-03-20
lib lend 1 otto 2026-03-20
lib lend 1 tom 2026-03-21
lib lend 2 tom 2026-03-21
lib lend 2 mia 2026-03-22
lib lend 2 tom 2026-03-22
lib lend 3 tom 2026-03-22
lib lend 4 tom 2026-03-23
lib lend 4 mia 2026-03-23
lib lend 1 mia 2026-12-25
