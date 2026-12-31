rm -f history.db
lib() { echo "> $*"; python3 library.py history.db "$@" || echo "exit $?"; }
lib add-book "Dune" "Frank Herbert" 2
lib add-book "Heidi" "Johanna Spyri" 1
lib add-member tom
lib add-member mia
lib history tom
lib lend 2 tom 2026-03-01
lib lend 1 mia 2026-03-02
lib lend 1 tom 2026-03-03
lib return 2 tom 2026-03-04
lib lend 2 tom 2026-03-05
lib history tom
lib history mia
lib history otto
