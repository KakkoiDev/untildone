# Write a tiny library of unit converters, one file each

## Steps
- [ ] Write km_to_m.py with the function km_to_m(x) that returns x * 1000
  check: `python3 -c 'from km_to_m import km_to_m; assert abs(km_to_m(10) - (10000)) < 0.01'`
- [ ] Write m_to_cm.py with the function m_to_cm(x) that returns x * 100
  check: `python3 -c 'from m_to_cm import m_to_cm; assert abs(m_to_cm(10) - (1000)) < 0.01'`
- [ ] Write kg_to_g.py with the function kg_to_g(x) that returns x * 1000
  check: `python3 -c 'from kg_to_g import kg_to_g; assert abs(kg_to_g(10) - (10000)) < 0.01'`
- [ ] Write hours_to_minutes.py with the function hours_to_minutes(x) that returns x * 60
  check: `python3 -c 'from hours_to_minutes import hours_to_minutes; assert abs(hours_to_minutes(10) - (600)) < 0.01'`
- [ ] Write days_to_hours.py with the function days_to_hours(x) that returns x * 24
  check: `python3 -c 'from days_to_hours import days_to_hours; assert abs(days_to_hours(10) - (240)) < 0.01'`
- [ ] Write c_to_f.py with the function c_to_f(x) that returns x * 9 / 5 + 32
  check: `python3 -c 'from c_to_f import c_to_f; assert abs(c_to_f(10) - (50)) < 0.01'`
- [ ] Write f_to_c.py with the function f_to_c(x) that returns x minus 32, times 5 / 9
  check: `python3 -c 'from f_to_c import f_to_c; assert abs(f_to_c(10) - (-12.2222)) < 0.01'`
- [ ] Write dozen_to_units.py with the function dozen_to_units(x) that returns x * 12
  check: `python3 -c 'from dozen_to_units import dozen_to_units; assert abs(dozen_to_units(10) - (120)) < 0.01'`
- [ ] Write half.py with the function half(x) that returns x / 2
  check: `python3 -c 'from half import half; assert abs(half(10) - (5)) < 0.01'`
- [ ] Write square.py with the function square(x) that returns x * x
  check: `python3 -c 'from square import square; assert abs(square(10) - (100)) < 0.01'`
- [ ] Write README.md that lists all ten functions
  check: `grep -q km_to_m README.md && grep -q square README.md && grep -q half README.md`
