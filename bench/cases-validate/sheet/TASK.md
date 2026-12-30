Build a small spreadsheet for the command line. `python3 sheet.py FILE.csv` reads a table from a CSV file, works out its formulas and prints the finished table as CSV. Give each part a file of its own: reading a formula, working out the cells, and writing the table.

Columns are called A, B, C and so on, at most 26 of them; rows count from 1. So B3 is the second cell of the third row. A cell holds nothing, a number like `12`, `-3` or `2.50`, a formula that begins with `=`, or else a text.

A formula has numbers, names of cells, `+`, `-`, `*`, `/`, a minus in front, parentheses, and these functions of a range of cells: `SUM(A1:B3)`, `MIN(...)`, `MAX(...)`, `AVG(...)` and `COUNT(...)`. Spaces mean nothing, and small letters are the same as capital ones. `*` and `/` bind more than `+` and `-`; operators of the same strength go from left to right.
- An empty cell counts as 0 in a calculation. The functions only look at cells with numbers in them, also numbers that came out of a formula: texts and empty cells are left out. SUM and COUNT of no numbers are 0; MIN, MAX and AVG of no numbers are `#EMPTY`.
- A formula may be nothing but the name of a cell; then it gives what is in that cell, also a text, and 0 for an empty one.

When a formula cannot be worked out, its cell shows one of these:
- `#BAD` when it cannot be read;
- `#REF` when it names a cell outside of the table;
- `#CIRCLE` when it needs its own result, by itself or through other cells, and also when it needs a cell of such a circle;
- `#TEXT` when it calculates with a text;
- `#ZERO` when it divides by 0.
A formula that uses a cell with such an error, also inside a range, shows the same error. When there are several, the first one from left to right counts; a range is looked at row by row.

Numbers are printed without a point when they are whole, otherwise rounded to 2 decimals without zeros at the end: `2.5`, `0.33`. That is so for the numbers that were in the file too. Texts are printed as they are, with quotes only where CSV needs them. Rows that are shorter than the longest one are filled up with empty cells.

In the folder examples, each .csv file has a file of the same name ending in .out: that is what must come out for it.
