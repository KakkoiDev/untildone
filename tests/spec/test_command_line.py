"""The command line, the settings files and the environment: what is said counts, in its order; what is wrong is said and does nothing; and a
folder of somebody else chooses neither where the key goes nor what is started."""
import subprocess

from harness import BIN, Case, proves


NOBODY = "http://127.0.0.1:9/v1"   # no test may reach a model server of this machine, also when what it proves is broken


class CommandLine(Case):
    def setUp(self):
        super().setUp()
        self.env["UNTILDONE_URL"] = NOBODY

    def two(self, *args, **env):
        """(exit code, stdout, stderr), without a terminal."""
        done = subprocess.run([BIN, *map(str, args)], cwd=self.root, env={**self.env, **env}, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=60)
        return done.returncode, done.stdout, done.stderr

    def everything(self):
        """Every file and folder under the project, its parent and the home. The folder of the queue is untildone's own, a queue in it is not."""
        return sorted(str(p.relative_to(self.base)) for p in self.base.rglob("*") if p != self.base / "line")

    @proves("P675")
    def test_an_empty_check_or_folder_is_not_taken_for_none(self):
        """`--check "$CHECK"` with no CHECK: a check of spaces passed whatever was made (SUCCESS), and an empty one left the model to write its own."""
        before = self.everything()
        for line in (["run", "x", "--check", " "], ["run", "x", "--check="], ["rework", "--check", ""], ["queue", "add", "x", "--check", "\t"],
                     ["run", "x", "--dir", ""], ["run", "x", "--dir="], ["queue", "add", "x", "--dir", " "], ["check", "--dir", ""]):
            with self.subTest(line=line):
                code, out, err = self.two(*line)
                self.assertEqual((code, out), (2, ""), err)
                self.assertIn(f"{line[-2] if not line[-1].endswith('=') else line[-1][:-1]} is empty", err)
                self.assertEqual(self.everything(), before)
        self.assertEqual(self.two("run", "x", "--check", "true", "--dir", ".", "--dry-run")[0], 0)
