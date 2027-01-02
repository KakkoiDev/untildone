def cost(work, rates):
    sixtieths = {}
    for day, name, minutes, project in work:
        sixtieths[project] = sixtieths.get(project, 0) + minutes * rates[name] * 100
    return {p: (2 * s + 60) // 120 for p, s in sixtieths.items()}
