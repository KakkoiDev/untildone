rm -f return.db
lib() { echo "> $*"; python3 library.py return.db "$@" || echo "exit $?"; }
lib add-book "Dune" "Frank Herbert" 1
lib add-book "Heidi" "Johanna Spyri" 1
lib add-member tom
lib add-member mia
lib lend 1 tom 2026-03-01
lib return 1 mia 2026-03-05
lib return 2 tom 2026-03-05
lib return 1 tom 2026-03-15
lib return 1 tom 2026-03-16
lib lend 1 mia 2026-03-16
lib return 1 mia 2026-04-10
lib lend 1 tom 2026-04-10
lib return 1 tom 2026-04-25
