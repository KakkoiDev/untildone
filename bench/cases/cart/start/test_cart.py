from cart import subtotal, with_tax
assert subtotal([10, 20]) == 30, "subtotal([10, 20]) should be 30"
assert subtotal([]) == 0, "subtotal([]) should be 0"
assert round(with_tax(100), 2) == 110, "with_tax(100) should be 110 (10 percent tax added)"
print("ok")
