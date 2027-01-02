package worker

import "testing"

const (
	shopTask = "The files in FOLDER:\n- products.csv: a first line `code,name,price,stock`, then one product on each line. The price has two decimals.\n" +
		"- customers.csv: a first line `name,discount`, then one customer on each line. The discount is in whole percent. A customer who is not in the file has no discount.\n" +
		"- orders.txt: an order begins with `order NUMBER CUSTOMER DATE`, with DATE as YYYY-MM-DD. The lines after it, up to the next order, are `CODE COUNT`. Empty lines mean nothing.\n\n" +
		"An order with a code that is not in products.csv is a wrong order. For any other number: `No invoice NUMBER`.\n- `problems`: `NUMBER unknown CODE` for the first unknown code of a wrong order."
	products   = "code,name,price,stock\nTEA,Green tea,3.35,10\nCUP,Cup,4.50,3\n"
	customers  = "name,discount\nmia,10\nben,50\n"
	shopOrders = "order 1 mia 2026-01-05\nTEA 1\nCUP 1\n\norder 2 tom 2026-01-20\nTEA 2\n"

	pricesTask = "`python3 invoice.py FILE` prints an invoice. A line of FILE is `NAME COUNT PRICE`; the price has two digits after the point, like `2.50`. For each line it prints `NAME AMOUNT`."
	prices     = "tea 2 3.50\ncup 1 4.00\n"
	pointsTask = "Each line of FILE is `x,y,label` with whole numbers x and y. Where the label is `?`, it prints the label of the nearest point."
	points     = "1,1,cat\n9,9,dog\n2,2,?\n"
	keysTask   = "`python3 config.py BASE EXTRA` puts two settings files together. Both have one `key=value` on each line."
	keys       = "name=Notes\nsize=12\n"
	loginsTask = "`python3 logins.py FILE` finds attackers. A line of FILE is `ADDRESS ok` or `ADDRESS failed`. It prints each address, as `ADDRESS COUNT`."
	logins     = "10.0.0.1 ok\n10.0.0.2 failed\n"
	wordsTask  = "A line of FILE is `WORD COUNT`. It adds the counts."
	iniTask    = "FILE has a section `[main]`, and after it one `key=value` on each line. It prints the values."
	ini        = "[main]\nname=Notes\nsize=12\n"
)

// P1113; the cases are from real runs, but for the last ones.
func TestACaseHasTheFormThatTheTaskGives(t *testing.T) {
	for _, c := range []struct {
		task, example, text string
		odd                 bool
	}{
		// the first line, or the section, that every such file has
		{shopTask, customers, "", true},
		{shopTask, customers, "anna,10\n", true},
		{shopTask, customers, "name,discount\n", false},
		{iniTask, ini, "name=Notes\n", true},
		{iniTask, ini, "[main]\nname=My own notes\n", false},
		{iniTask, ini, "a=b\n[main]\nname=My own notes\n", false},
		// lines of which the task speaks, and the person's file has none
		{wordsTask + " Lines that begin with # are comments.", "a 1\nb 2\n", "# hi\na 1\n", false},
		{wordsTask + " A line that starts with `>` belongs to the one before it.", "a 1\nb 2\n", "a 1\n> and more of it\n", false},
		{wordsTask + " A line that starts with `>` belongs to the one before it.", "a 1\nb 2\n", "a big 1\n", true},
		{wordsTask, "a 1\nb 2\n", "# hi there\na 1\n", true},
		// a part too many, or one of another kind
		{shopTask, shopOrders, "order 1 Ann Lee 2026-01-15\nTEA 2\n", true},
		{shopTask, shopOrders, "order 1 anna 15.01.2026\nTEA 2\n", true},
		{shopTask, customers, "name,discount\nanna,10.0\n", true},
		{shopTask, products, "code,name,price,stock\nA1,Tea, green,1.00,5\n", true},
		{shopTask, products, "code,name,price,stock\nA1,\"Tea, green\",1.00,5\n", true},
		{shopTask + " The files are CSV.", products, "code,name,price,stock\nA1,\"Tea, green\",1.00,5\n", false},
		{shopTask, products + "POT,\"Pot, big\",1.00,5\n", "code,name,price,stock\nA1,\"Tea, green\",1.00,5\n", false},
		{pricesTask, prices, "green tea 2 3.50\n", true},
		{pointsTask, points, "1.0,1,cat\n2,2,?\n", true},
		{keysTask, keys, "size = 14\n", true},
		{loginsTask, logins, "alice smith failed\n", true},
		{loginsTask, logins, "alice ok\nbob@example.com failed\n", false},
		// what has the form counts, however rare it is
		{shopTask, shopOrders, "order 7 anna 2026-01-15\nTEA 0\n\norder 7 ben 2026-01-16\nZZ 1\n", false},
		{shopTask, shopOrders, "order 1 anna 2026-01-15\norder 2\n", false},
		{shopTask, shopOrders, "", false},
		{shopTask, products, "code,name,price,stock\r\nA1,Tea pot,12.50,10\r\n", false},
		{pointsTask, points, "-3,-4,cat\n0,0,\n-1,0,?\n", false},
		{"EDITS has pairs of lines: `- OLD` and after it `+ NEW`.", "- old\n+ new\n- a b\n+ c\n", "- b\n+ \n", false},
		{keysTask, keys, "color=a=b c\nempty=\n", false},
		// the task says what happens with input of another form
		{pricesTask + " For a line that has not three parts it prints `error: line N`.", prices, "green tea 2 3.50\n", false},
		{pricesTask + " When COUNT is no number, the line counts as 1.", prices, "tea x 3.50\n", false},
		{pricesTask + " All other lines are left out.", prices, "green tea 2 3.50\n", false},
		{shopTask + " A customers.csv without the first line is read as well.", customers, "anna,10\n", false},
		{iniTask + " A file without a section has the values of `[main]`.", ini, "name=Notes\n", false},
		{keysTask + " Spaces around `=` do not count.", keys, "size = 14\n", false},
		// nobody can say what the form is: the person's own file has another one, or the task gives none
		{pricesTask, prices + "-- end\n", "green tea 2 3.50\n", false},
		{"It prints the words of FILE. For each line it prints `WORD COUNT`.", "a b\nc d\n", "a\n", false},
		{"A line of FILE is `push QUEUE TEXT`.", "push mail hello\npush jobs build\n", "push mail hello you there\n", false},
	} {
		if got, _ := notTheForm(c.task, c.example, c.text); (got != "") != c.odd {
			t.Errorf("%q: %q", c.text, got)
		}
	}
}
