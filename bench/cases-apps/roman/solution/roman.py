import sys
try:
    n=int(sys.argv[1]); assert 0<n<4000
except (ValueError,IndexError,AssertionError):
    sys.exit("a number from 1 to 3999, please")
o=""
for v,s in zip((1000,900,500,400,100,90,50,40,10,9,5,4,1),"M CM D CD C XC L XL X IX V IV I".split()):
    while n>=v: o+=s; n-=v
print(o)
