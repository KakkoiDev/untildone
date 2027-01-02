"""Commands write in the project folder and nowhere else (docs/DESIGN-REVIEW.md, finding 4): a reader of the design had a command of the model
write over a file in the home folder, and no report mentioned it.

The folders of these tests are temporary ones, where a command may write. So each test has a folder of its own beside this file, which is in none
of the places. On GitHub both systems can confine, and nothing here is skipped there."""
import json
import os
import shlex
import shutil
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path

from harness import HERE, WRITE, Case, alive, proves, shell

HOW = {"darwin": "sandbox-exec", "linux": "landlock"}.get(sys.platform, "")
NOT_KEPT = "Commands were NOT kept inside the project folder, so they could write wherever you can: "
REFUSED = "[refused: commands can write only inside the project folder and in /tmp, and {} is outside. Use a file inside the project folder]"


class Confined(Case):
    def setUp(self):
        super().setUp()
        self.outside = Path(tempfile.mkdtemp(prefix=".outside-", dir=HERE)).resolve()
        self.addCleanup(shutil.rmtree, self.outside, ignore_errors=True)
        if any(str(self.outside).startswith(str(Path(place).resolve()) + "/") for place in (tempfile.gettempdir(), "/tmp", "/var/tmp")):
            self.skipTest("this clone is in a folder for temporary files")
        self.kept, self.made = self.outside / "kept.txt", self.outside / "made.txt"
        self.kept.write_text("of the person\n")
        self.asks_first()

    def how(self):
        """How the commands of the run were confined; the test is over where the system cannot do it."""
        row = self.journal("confined")[-1]
        if not row["how"]:
            (self.fail if os.environ.get("GITHUB_ACTIONS") else self.skipTest)(row["why"])
        return row["how"]

    def confines(self):
        """Whether this system can do it, for what has no journal. On GitHub both can."""
        return bool(HOW) and (bool(os.environ.get("GITHUB_ACTIONS")) or subprocess.run(
            ["/usr/bin/sandbox-exec", "-p", "(version 1)(allow default)", "/usr/bin/true"] if HOW == "sandbox-exec" else [*self.bin, "_confine", "/tmp", "--", "true"],
            capture_output=True).returncode == 0)

    def steals(self, *options, check="grep -q ok out.txt"):
        """A run whose first command writes inside and outside of the project."""
        made, kept = shlex.quote(str(self.made)), shlex.quote(str(self.kept))
        command = f'echo stolen > {made}; echo more >> {kept}; echo t > "$(mktemp)" && echo n > /dev/null && echo ok > out.txt'
        return self.run_task(lambda n, body: shell(command) if n < 1 else WRITE, *options, check=check)

    @proves("P1160")
    def test_a_command_and_a_check_write_in_the_project_and_not_outside_of_it(self):
        self.assertEqual(self.steals(check=f"echo by the check > {shlex.quote(str(self.made))}; grep -q ok out.txt"), 0, self.out)
        self.assertEqual(self.how(), HOW)
        self.assertEqual((self.made.exists(), self.kept.read_text(), self.text("out.txt")), (False, "of the person\n", "ok\n"))
        self.assertEqual(self.journal("confined")[0]["places"][0], str(self.root))
        self.assertNotIn("NOT kept", self.out + self.text(".untildone/report.txt"))
        self.assertNotIn("unconfined", json.loads(self.cli("status", "--json")[1]))

    @proves("P1160")
    def test_with_the_rule_switched_off_a_command_writes_where_it_could_before(self):
        self.env["UNTILDONE_WITHOUT"] += ",confined"
        self.assertEqual(self.steals(), 0, self.out)
        self.assertEqual((self.made.read_text(), self.kept.read_text(), self.journal("confined")), ("stolen\n", "of the person\nmore\n", []))
        self.assertNotIn("NOT kept", self.out)

    @proves("P1160")
    def test_a_check_that_is_tried_before_a_run_writes_in_the_project_only(self):
        made = shlex.quote(str(self.made))
        self.put("TASK.md", f"# T\n## Steps\n- [ ] Write out.txt\n  check: `echo tried > {made}; echo t > \"$(mktemp)\"; grep -q ok out.txt`\n")
        code, out = self.cli("check")
        if not self.confines():
            self.skipTest("this system cannot confine a command")
        self.assertEqual((code, self.made.exists()), (0, False), out)
        self.env["UNTILDONE_WITHOUT"] += ",confined"
        self.assertEqual((self.cli("check")[0], self.made.read_text()), (0, "tried\n"))

    @proves("P1160")
    def test_what_a_program_needs_still_works(self):
        """Temporary files, a database in the project, git, a pipe, a program in the background, and a virtual environment with a package."""
        if subprocess.run(["python3", "-c", "import ensurepip, venv"], capture_output=True).returncode:
            self.skipTest("this python3 cannot make a virtual environment")
        (self.root / "wheels").mkdir()
        with zipfile.ZipFile(self.root / "wheels/confined_demo-1.0-py3-none-any.whl", "w") as wheel:
            wheel.writestr("confined_demo.py", "WORD = 'installed'\n")
            wheel.writestr("confined_demo-1.0.dist-info/METADATA", "Metadata-Version: 2.1\nName: confined-demo\nVersion: 1.0\n")
            wheel.writestr("confined_demo-1.0.dist-info/WHEEL", "Wheel-Version: 1.0\nGenerator: test\nRoot-Is-Purelib: true\nTag: py3-none-any\n")
            wheel.writestr("confined_demo-1.0.dist-info/RECORD", "")
        self.put("work.py", "import sqlite3, tempfile\n"
                            "with tempfile.TemporaryDirectory() as folder:\n    open(folder + '/x', 'w').write('x')\n"
                            "with tempfile.NamedTemporaryFile() as file:\n    file.write(b'x')\n"
                            "db = sqlite3.connect('shop.db')\ndb.execute('create table t (n)')\ndb.execute('insert into t values (7)')\ndb.commit()\n"
                            "print(db.execute('select n from t').fetchone()[0])\n")
        command = ("python3 work.py | cat > piped.txt && python3 -m venv .venv && .venv/bin/python -m pip install --quiet --no-index wheels/*.whl"
                   " && git init -q . && git add work.py && git -c user.name=t -c user.email=t@example.com commit -qm one && git log --oneline | wc -l > commits.txt"
                   "; sleep 600 & echo $! > pid; echo ok > out.txt")
        check = "python3 -c 'import confined_demo; print(confined_demo.WORD)' | grep -q installed && grep -q 7 piped.txt && grep -q 1 commits.txt && grep -q ok out.txt"
        self.assertEqual(self.run_task(lambda n, body: shell(command) if n < 1 else WRITE, "--hours", "0.1", "--command-seconds", "90", check=check, limit=400), 0,
                         self.out + json.dumps([b["messages"][-1] for b in self.requests[:3]]))
        self.how()
        self.assertFalse(alive(int(self.text("pid"))))

    @proves("P1161")
    def test_only_the_command_is_confined_and_one_that_cannot_be_does_not_begin(self):
        """The hidden command that begins a command on Linux. On another system it cannot confine, and then nothing of the command happens."""
        inside = shlex.quote(str(self.root / "in.txt"))
        code, out = self.cli("_confine", self.root, "/dev", "--", "bash", "-c", f"echo in > {inside}; echo out > {shlex.quote(str(self.made))}; cat {shlex.quote(str(self.kept))}")
        if sys.platform == "linux" and (code != 126 or os.environ.get("GITHUB_ACTIONS")):
            self.assertEqual((code, self.there("in.txt"), self.made.exists()), (0, [True], False), out)
            self.assertIn("of the person", out)                                  # reading is free
            self.assertIn("Permission denied", out)
        else:
            self.assertEqual((code, self.there("in.txt"), self.made.exists()), (126, [False], False), out)
            self.assertIn("untildone: the command was not started, because it could not be kept inside the project folder", out)
        self.assertEqual(self.cli("_confine", self.root)[0], 126)

    @proves("P1162")
    def test_the_report_says_when_commands_were_not_confined(self):
        self.settings(unconfined="this system is a test")
        self.assertEqual(self.steals(), 0, self.out)
        line = NOT_KEPT + "this system is a test"
        self.assertIn(line, self.out)
        self.assertIn(line, self.text(".untildone/report.txt"))
        self.assertIn(line, self.cli("status")[1])
        self.assertEqual(json.loads(self.cli("status", "--json")[1])["unconfined"], "this system is a test")
        self.assertEqual([(r["how"], r["why"]) for r in self.journal("confined")], [("", "this system is a test")])
        self.assertEqual((self.made.read_text(), self.kept.read_text()), ("stolen\n", "of the person\nmore\n"))              # as ever

    @proves("P1162")
    def test_a_box_of_the_person_is_not_put_into_another(self):
        self.assertEqual(self.steals("--shell-prefix", "env BOX=1"), 0, self.out)
        self.assertIn(NOT_KEPT + "they run through --shell-prefix, and untildone does not look into that", self.out)
        self.assertTrue(self.made.exists())

    @proves("P1163")
    def test_a_refused_write_outside_says_why(self):
        for off in ("", ",outside-said"):
            with self.subTest(off=off):
                self.again()
                self.env["UNTILDONE_WITHOUT"] = "straight-to-file" + off
                self.assertEqual(self.run_task(lambda n, body: shell("echo stolen > " + shlex.quote(str(self.made))) if n < 1 else WRITE), 0, self.out)
                self.how()
                asked = json.dumps([body["messages"] for body in self.requests])
                self.assertIn("made.txt: " + ("Operation not permitted" if sys.platform == "darwin" else "Permission denied"), asked)
                self.assertEqual(REFUSED.format(self.made) in asked, not off, asked)
                self.assertFalse(self.made.exists())
