rm -f import.db
lib() { echo "> $*"; python3 library.py import.db "$@" || echo "exit $?"; }
lib import good.csv
lib import two-values.csv
lib import no-title.csv
lib import no-author.csv
lib import no-copies.csv
lib search i
lib search a
lib add-book "Heidi" "Johanna Spyri" 1
