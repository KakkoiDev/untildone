import subprocess,sys
def test_a():
    assert "apple" in subprocess.check_output([sys.executable,"csvjson.py","data/orders.csv"],text=True)
