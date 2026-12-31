Build an interpreter for a small programming language called Mini. `python3 mini.py FILE` runs the program in FILE. Give each part a file of its own: cutting the text into tokens, making a tree of them, and running the tree.

Mini has whole numbers, texts in double quotes (with nothing special in them), `true`, `false`, `nil` and lists like `[1, "a", [2]]`. `#` begins a comment that goes to the end of the line. Line ends and spaces mean nothing, except inside a text and at the end of a comment.

Statements:
- `let NAME = EXPR;` makes a variable in the block where it stands; one of the same name outside is hidden there. `NAME = EXPR;` changes the nearest variable of that name. `NAME[EXPR] = EXPR;` changes a place in a list.
- `print EXPR;` prints the value on a line. A text is printed without quotes. A list is printed like `[1, a, [2]]`, with texts without quotes as well.
- `if EXPR { ... }`, with `else { ... }` or `else if EXPR { ... }` after it when wanted. `while EXPR { ... }`. `{` and `}` always make a block.
- `fn NAME(A, B) { ... }` makes a function. `return EXPR;` ends it with a value, `return;` or its end gives `nil`. A function sees the variables around the place where it was made, also after that block has ended, and can call itself. Functions are values: they can be given to functions and returned.
- An expression with `;` after it is a statement too.

Expressions, from what binds least to what binds most: `or`; `and`; `==` and `!=`; `<`, `<=`, `>` and `>=`; `+` and `-`; `*`, `/` and `%`; `not` and `-` in front; calls `f(1, 2)` and places in a list `a[0]`. Operators of the same strength are worked out from left to right, and `(` `)` go first.
- `and` and `or` work out the right side only when it is needed, and give `true` or `false`. `false`, `nil` and `0` count as false, everything else as true.
- `+` adds numbers, joins two texts, and joins two lists to a new one. `/` divides whole numbers and cuts off what is behind the point, towards zero; `%` is the rest that this leaves, so `-7 / 2` is `-3` and `-7 % 2` is `-1`. `<` and the like compare two numbers or two texts.
- `==` compares by value, lists too. Values of different kinds are not equal.
- `len(X)` is the length of a text or a list, `push(LIST, X)` puts X at the end of the list and gives `nil`, `str(X)` is the text that `print` would print.

When a program goes wrong while it runs, what it printed before stays, then one line `error on line N: MESSAGE` is printed on the normal output, and mini.py ends with exit code 1. N is the line of the operator, of the name, or of the `(` or `[` where it went wrong. The messages:
- `no variable NAME`, for a name that is not there when it is read or changed;
- `division by zero`, for `/` and `%`;
- `wrong kind of value`, for an operator with values it does not work on, for a call of something that is no function, for a place in something that is no list, and for `len`, `push` with wrong values;
- `wrong number of values`, for a call with too many or too few, `len`, `push` and `str` too;
- `no such place`, for a place in a list that is not there. The first place is 0, and there are none below it.

When a program cannot be read, nothing of it runs: only `cannot read line N` is printed, with the line of the first token that does not fit, and mini.py ends with exit code 1. The end of the file is on its last line.

The folder examples has programs that end in .mini, and beside each one a file of the same name that ends in .out with what is printed for it.

Each step has an example of its own: NAME.sh shows how it is used, and NAME.out is what is printed for `bash NAME.sh`: each command after a `>`, and below it what the program prints for it. The folder small belongs to them.

## Steps

1. Write lexer.py, which cuts the text into tokens with their lines, tree.py, which makes the tree, runner.py, which runs it, and mini.py: `print` with numbers, texts, `true`, `false` and `nil`.
   check: `bash tokens.sh | diff - tokens.out`
2. Add the operators and `(` `)` to tree.py and runner.py.
   check: `bash sums.sh | diff - sums.out`
3. Add variables, blocks, `if` and `while` to tree.py and runner.py.
   check: `bash names.sh | diff - names.out`
4. Add lists, places in them, `len`, `push` and `str` to tree.py and runner.py.
   check: `bash lists.sh | diff - lists.out`
5. Add functions, calls and `return` to tree.py and runner.py.
   check: `bash calls.sh | diff - calls.out`
6. Add what is printed when a program goes wrong while it runs, `error on line N: MESSAGE`, to runner.py and mini.py.
   check: `bash wrong.sh | diff - wrong.out`
7. Add what is printed when a program cannot be read, `cannot read line N`, to lexer.py, tree.py and mini.py.
   check: `bash unread.sh | diff - unread.out`
8. Try the whole program mini.py, and repair what is not right.
   check: `for f in examples/*.mini; do python3 mini.py $f | diff - ${f%.mini}.out || exit 1; done`
