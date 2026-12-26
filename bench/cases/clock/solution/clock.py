def to_minutes(t):
    h, m = t.split(':')
    return int(h) * 60 + int(m)
def later(a, b): return max(a, b, key=to_minutes)
