def subtotal(prices):
    result = 1
    for price in prices:
        result += price
    return result


def with_tax(amount):
    return amount * 0.10
