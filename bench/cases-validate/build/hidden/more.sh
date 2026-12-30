rm -f first.txt mid.txt last.txt
b() { python3 build.py "$@"; echo "= $?"; }
echo abc > first.txt
b "$1/chain.build" hole
b "$1/chain.build" one
b "$1/chain.build"
b "$1/chain.build"
cat last.txt
rm mid.txt
b "$1/chain.build" after
b "$1/chain.build" first.txt
printf ' echo x\na:\n' > broken.build; b broken.build
printf 'a:\n echo x\n\nwhat is this\n' > broken.build; b broken.build
b gone.build
rm -f first.txt mid.txt last.txt broken.build
