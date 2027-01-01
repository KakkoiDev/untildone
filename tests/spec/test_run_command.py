"""What `run` is given on the command line is used, or it is said that it is not."""
import unittest

from harness import Case, kind, shell


class Protect(Case):
    def test_a_path_as_the_shell_completes_it_protects_the_file(self):
        for pattern in ("./a.txt", str(self.root / "a.txt")):
            with self.subTest(pattern):
                self.again()
                code = self.run_task(lambda n, body: shell("echo model > a.txt; echo ok > out.txt"), "--protect", pattern)
                self.assertEqual((code, self.text("a.txt")), (0, "a\n"), self.out)


class Draft(Case):
    def test_a_check_of_several_lines_comes_back_whole(self):
        check = "python3 count.py | grep -q 1\npython3 count.py | grep -q zzz"

        def script(n, body):
            if kind(body) == "plan":
                return {"steps": [{"do": "write count.py that prints the number of lines of a.txt", "creates": ["count.py"], "expect": ""}]}
            return {"file": "count.py", "check": check}

        self.model(script)
        code, out = self.cli("draft", "make count.py", "--url", self.models[-1].url)
        self.assertEqual(code, 0, out)
        self.put("count.py", "print(1)\n")  # passes the first line, not the second
        code, out = self.cli("check")
        self.assertIn("python3 count.py | grep -q zzz", out)
        self.assertNotIn("passes already", out)
        self.assertIn("fails now as it should", out)


if __name__ == "__main__":
    unittest.main()
