rm -f example.db
lib() { python3 library.py example.db "$@"; }
lib add-book "The Hobbit" "J. R. R. Tolkien" 1
lib add-book "Emma" "Jane Austen" 2
lib import more.csv
lib add-member anna
lib add-member "Ben Li"
lib add-member anna
lib lend 1 anna 2026-01-20
lib lend 1 "Ben Li" 2026-01-21
lib lend 3 "Ben Li" 2026-01-25
lib search ende
lib late 2026-02-10
lib return 1 anna 2026-02-06
lib return 1 anna 2026-02-06
lib lend 1 "Ben Li" 2026-02-07
lib history "Ben Li"
lib top 2
