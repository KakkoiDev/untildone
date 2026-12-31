rm -f add.db
lib() { echo "> $*"; python3 library.py add.db "$@" || echo "exit $?"; }
lib add-book "Dune" "Frank Herbert" 2
lib add-book "Heidi" "Johanna Spyri" 1
lib add-member tom
lib add-member "Mia Wong"
lib add-member tom
lib add-member eva
