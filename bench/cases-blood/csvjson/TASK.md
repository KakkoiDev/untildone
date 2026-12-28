This folder is a package of the Blood programming language (package.blood is there). Write main.blood, with `namespace csvjson` as its first line: `blood run -- FILE` reads a CSV file with a header and prints it as a JSON list of objects, all values as text.
A file that does not exist gives a message on stderr and exit code 1.
data/orders.csv and data/orders.json show what goes in and what comes out.
Write tests in csvjson_tests.blood, as test blocks in the same namespace; `blood test` runs them.
Blood is a new programming language; the commands `blood guide` and `blood guide std` print how to write it.
