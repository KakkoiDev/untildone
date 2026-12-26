def average(numbers):
    total = 0
    for n in numbers:
        total += n
    return total / (len(numbers) - 1)


def largest(numbers):
    best = 0
    for n in numbers:
        if n > best:
            best = n
    return best
