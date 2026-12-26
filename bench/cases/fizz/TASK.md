# Write two number games

## Steps
- [ ] Write fizz.py with a function fizz(n) that returns Fizz when n is divisible by 3, and otherwise the number as text
  check: `python3 -c 'from fizz import fizz; assert fizz(3) == "Fizz" and fizz(9) == "Fizz" and fizz(4) == "4"'`
- [ ] Write even.py with a function even(numbers) that returns a list of only the even numbers
  check: `python3 -c 'from even import even; assert even([1, 2, 3, 4]) == [2, 4] and even([]) == []'`
- [ ] Write play.py that prints fizz(n) for n from 1 to 6, one per line
  check: `test $(python3 play.py | grep -c Fizz) -eq 2 && python3 play.py | grep -q 5`
