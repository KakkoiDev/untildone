import subprocess,sys
def test_a():
    assert subprocess.check_output([sys.executable,"roman.py","4"],text=True)=="IV\n"
