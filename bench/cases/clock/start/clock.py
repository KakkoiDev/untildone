def to_minutes(text):
    hours, minutes = text.split(".")
    return int(hours) * 60 + minutes


def later(a, b):
    return a if to_minutes(a) < to_minutes(b) else b
