rm -f first.db
lib() { python3 library.py first.db "$@"; echo "exit $?"; }
lib add-book "Zoo" "O'Brien" 1
lib add-book "100% Me" "Ada_B" 3
lib add-book "atlas" "Zoe" 1
lib add-book "Atlas" "Zoe" 5
lib add-book "Zoo" "Kim" 2
lib search "%"
lib search _b
lib search ZO
lib search "o'b"
lib search nothing
lib add-member "O'Neil"
lib add-member kim
lib lend 9 nobody 2026-01-01
lib lend 1 nobody 2026-01-01
lib lend 1 "O'Neil" 2028-02-20
lib lend 1 "O'Neil" 2028-02-21
lib lend 1 kim 2028-02-21
lib lend 2 "O'Neil" 2028-02-22
lib lend 5 "O'Neil" 2028-02-22
lib lend 1 "O'Neil" 2028-02-23
lib lend 3 "O'Neil" 2028-02-23
lib return 2 kim 2028-02-24
lib return 1 "O'Neil" 2028-03-05
lib return 2 "O'Neil" 2028-03-15
lib return 2 nobody 2028-03-15
