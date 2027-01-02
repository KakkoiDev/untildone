def add(work, key):
    out = {}
    for piece in work:
        out[piece[key]] = out.get(piece[key], 0) + piece[2]
    return out


def clock(minutes):
    return "%d:%02d" % divmod(minutes, 60)
