# Give a function a better name

## Steps
- [ ] Rename the function get_px to get_price in shop.py and main.py
  check: `! grep -q get_px shop.py main.py && grep -q 'def get_price' shop.py && python3 main.py | grep -q 8`
- [ ] Add the item juice with price 4 to shop.py
  check: `python3 -c 'from shop import get_price; assert get_price("juice") == 4 and get_price("tea") == 3'`
