rm -f top.db
lib() { echo "> $*"; python3 library.py top.db "$@" || echo "exit $?"; }
lib add-book "Heidi" "Johanna Spyri" 2
lib add-book "Dune" "Frank Herbert" 2
lib add-book "Matilda" "Roald Dahl" 1
lib add-book "Ronja" "Astrid Lindgren" 1
lib add-member tom
lib add-member mia
lib top 3
lib lend 1 tom 2026-03-01
lib lend 2 tom 2026-03-01
lib lend 3 tom 2026-03-01
lib return 3 tom 2026-03-02
lib lend 3 mia 2026-03-03
lib top 1
lib top 2
lib top 10
