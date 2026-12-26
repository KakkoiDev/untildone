from clock import to_minutes, later
assert to_minutes("2:30") == 150, "to_minutes('2:30') should be 150"
assert later("9:15", "10:05") == "10:05", "later('9:15', '10:05') should be '10:05'"
print("ok")
