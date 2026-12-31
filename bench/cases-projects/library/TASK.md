Build a program for a small library that lends books. `python3 library.py FILE COMMAND ...` keeps everything in the SQLite database FILE, which it makes when it is not there, so that the next command finds it again. Give each part a file of its own: the database, the rules for lending, and the reports.

The database has these tables, with exactly these columns:
- books: id (whole number, the primary key), title, author, copies
- members: id (whole number, the primary key), name
- loans: id (whole number, the primary key), book (the id of the book), member (the id of the member), lent, due and back. The last three are dates written as YYYY-MM-DD; back is NULL while the book is still out.

Titles and names are sorted character by character, so capital letters come before small ones.

The commands. BOOK is the id of a book, NAME the name of a member, DATE a date written as YYYY-MM-DD.
- `add-book TITLE AUTHOR COPIES` prints `book ID` with its new id. The first id is 1, then 2 and so on.
- `add-member NAME` prints `member ID` in the same way. When there is a member of that name: `error: NAME is a member already`.
- `lend BOOK NAME DATE` lends one copy for 14 days and prints `due DATE`. The first of these that is so is printed instead: `error: no book BOOK`, `error: no member NAME`, `error: NAME has this book`, `error: NAME has 3 books`, `error: no copy left`.
- `return BOOK NAME DATE` takes it back and prints `returned`, or `returned N days late, fee AMOUNT` when DATE is after the due date. The fee is 0.20 for each day, printed with two decimals. When this member does not have this book now: `error: not lent`.
- `search TEXT` prints for each book with TEXT in its title or its author `ID TITLE by AUTHOR, LEFT of COPIES left`, by title, equal titles by id. Capital and small letters from a to z are the same here; every other character stands only for itself.
- `late DATE` prints for each book that is out and was due before DATE `DAYS NAME: TITLE`, the most days first, then by name, then by title.
- `history NAME` prints for each loan of the member `LENT BACK TITLE`, by the day on which they were lent, the earliest first, with `-` as BACK while the book is out. When there is no such member: `error: no member NAME`.
- `top COUNT` prints the COUNT books that were lent most often as `TIMES TITLE`, the most first, then by title. Books that were never lent are left out.
- `import CSV` adds books from a CSV file with the first line `title,author,copies` and prints `added N`. When a line does not have three values, has an empty title or author, or has copies that are not a whole number above 0, nothing at all is added and it prints `error: line N`, with the number of the first such line in the file; the first line is 1.

After a line that begins with `error:` the program ends with exit code 1 and has changed nothing, otherwise with 0.

example.sh is an example of how it is used, more.csv belongs to it, and example.out is what is printed for `bash example.sh`.
