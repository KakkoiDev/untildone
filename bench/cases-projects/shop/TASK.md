Build a program that keeps the books of a small shop. `python3 shop.py FOLDER COMMAND` reads the files in FOLDER and prints what COMMAND asks for. Give each part a file of its own: reading the files, the rules for money and stock, and each group of reports.

The files in FOLDER:
- products.csv: a first line `code,name,price,stock`, then one product on each line. The price has two decimals.
- customers.csv: a first line `name,discount`, then one customer on each line. The discount is in whole percent. A customer who is not in the file has no discount.
- orders.txt: an order begins with `order NUMBER CUSTOMER DATE`, with DATE as YYYY-MM-DD. The lines after it, up to the next order, are `CODE COUNT`. A code comes at most once in an order. Empty lines mean nothing.

An order with a code that is not in products.csv is a wrong order: it counts nowhere, only `problems` speaks of it. Orders are handled in the order of the file. An order that wants more of a product than is left is refused as a whole: it takes nothing from the stock and counts nowhere, only `problems` speaks of it. All other orders are good orders.

The discount of an order is its subtotal times the percent of the customer, rounded to whole cents, half a cent up. Its total is the subtotal less the discount. All amounts are printed with two decimals.

The commands:
- `stock`: for each product `CODE LEFT NAME` after all good orders, by code.
- `invoice NUMBER`: for a good order the line `Invoice NUMBER for CUSTOMER`, then for each line of the order `COUNT x NAME = AMOUNT`, then `Subtotal AMOUNT`, `Discount AMOUNT` and `Total AMOUNT`. For any other number: `No invoice NUMBER`.
- `customers`: for each customer with good orders `NAME ORDERS TOTAL`, the highest total first, equal ones by name.
- `months`: for each month with good orders `YYYY-MM ORDERS TOTAL`, the earliest first.
- `best COUNT`: the COUNT products of which most pieces were sold in good orders, as `PIECES NAME`, the most first, equal ones by code. Products that were not sold are left out.
- `problems`: in the order of the file, `NUMBER unknown CODE` for the first unknown code of a wrong order, or `NUMBER short CODE` for the first code of a refused order of which too little is left.

The folder data is an example. The folder expected has what is printed for it: stock.txt for `python3 shop.py data stock`, invoice-1.txt for `python3 shop.py data invoice 1`, invoice-4.txt for `python3 shop.py data invoice 4`, customers.txt, months.txt, best-2.txt for `python3 shop.py data best 2`, and problems.txt.
