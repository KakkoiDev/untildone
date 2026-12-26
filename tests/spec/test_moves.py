"""Files that are only moved, renamed or copied arrive as they were: no text of the model takes their place."""
import unittest

from harness import WRITE, Case, kind, offered, proves, shell

PICTURE = "real picture \x00\x01\n"
GONE = "test -s photos/p.jpg && test ! -e p.jpg"


def move(path, to, tool="move"):
    return {"thought": "", "tool": tool, "path": path, "to": to}


def forged(path, content="p.jpg\n"):
    return {**WRITE, "path": path, "content": content}


def delete(path):
    return {"thought": "", "tool": "delete", "path": path}


class Moves(Case):
    def turns(self):
        return [(r["tool"], r["ok"], r["check"]) for r in self.journal("turn")]

    def aside(self, name):
        return [p.read_text() for p in sorted((self.root / ".untildone/set-aside").rglob(name.split("/")[-1])) if str(p).endswith("/" + name)]

    # ---- the tools ----
    @proves("P97")
    def test_a_file_is_moved_with_its_content(self):
        self.put("p.jpg", PICTURE)
        self.steps(f"Move p.jpg into a new folder photos | {GONE}")
        self.assertEqual(self.run_task(lambda n, body: move("p.jpg", "photos"), task="TASK.md"), 0, self.out)      # there is no folder photos yet
        self.assertEqual((self.text("photos/p.jpg"), self.there("p.jpg"), self.turns()), (PICTURE, [False], [("move", True, True)]))
        self.assertEqual(set(offered(self.requests[0])), {"run", "read_file", "move"})                              # nothing is to be written
        self.assertIn("- move(path, to): ", self.requests[0]["messages"][0]["content"])

    @proves("P97")
    def test_other_steps_do_not_see_them(self):
        self.assertEqual(self.run_task(lambda n, body: WRITE), 0, self.out)
        self.assertFalse({"move", "copy"} & set(offered(self.requests[0])))
        self.assertNotIn("move(", self.requests[0]["messages"][0]["content"])

    @proves("P97")
    def test_a_folder_a_copy_and_a_pattern(self):
        for step, action, check, want in [
                ("Rename the folder in to out", move("in", "out"), "test -d out && test ! -e in", {"out/x.md": "x\n", "out/deep/y.md": "y\n"}),
                ("Copy the folder in to out", move("in", "out", "copy"), "test -d out", {"in/x.md": "x\n", "out/x.md": "x\n", "out/deep/y.md": "y\n"}),
                ("Copy the .md files from in to out", move("in/*.md", "out", "copy"), "test -s out/x.md", {"in/x.md": "x\n", "out/x.md": "x\n"})]:
            with self.subTest(step):
                self.setUp()
                self.put("in/x.md", "x\n")
                self.put("in/deep/y.md", "y\n")
                self.steps(f"{step} | {check}")
                self.assertEqual(self.run_task(lambda n, body: action, task="TASK.md"), 0, self.out)
                self.assertEqual({name: self.text(name) for name in want}, want)
                self.assertEqual(len(self.journal("turn")), 1)

    @proves("P97")
    def test_what_was_in_the_way_is_kept(self):
        self.put("b.txt", "older\n")
        self.steps("Rename a.txt to b.txt | test ! -e a.txt")
        self.assertEqual(self.run_task(lambda n, body: move("a.txt", "b.txt"), task="TASK.md"), 0, self.out)
        self.assertEqual((self.text("b.txt"), self.aside("b.txt")), ("a\n", ["older\n"]))

    @proves("P97")
    def test_the_same_protections_as_the_other_tools(self):
        self.put("test_it.sh", "test -e never\n")
        self.put("sub/test_too.sh", "test -e never\n")
        (self.base / "theirs.txt").write_text("theirs\n")
        (self.root / "link.txt").symlink_to(self.base / "theirs.txt")
        tries = [move("test_it.sh", "x.sh"), move("a.txt", "test_it.sh"), move("sub", "other"), move("a.txt", "../out.txt"), move("../theirs.txt", "b.txt"),
                 move("link.txt", "b.txt"), move("a.txt", ".untildone/state.json"), move(".untildone/state.json", "b.txt"), move("none.txt", "b.txt"), move("sub", "sub/deeper")]
        self.steps("Move the files where they belong | sh sub/test_too.sh && sh test_it.sh")
        self.run_task(lambda n, body: tries[n % len(tries)] if kind(body) == "action" else "no idea", "--turns", "20", "--stall-turns", "20", "--attempts", "1", task="TASK.md")
        turns = self.journal("turn")
        self.assertEqual([(r["tool"], r["ok"], r["changed"]) for r in turns[:len(tries)]], [("move", False, False)] * len(tries), self.out)
        self.assertEqual((self.text("a.txt"), (self.base / "theirs.txt").read_text(), self.there("test_it.sh", "sub/test_too.sh")), ("a\n", "theirs\n", [True, True]))

    # ---- a new text is no moved file ----
    @proves("P98")
    def test_a_new_text_in_the_place_of_the_moved_file(self):
        """What a 1.7B model did: it wrote photos/p.jpg with the text "p.jpg" and deleted the picture. The check was content."""
        self.put("p.jpg", PICTURE)
        self.steps(f"Move p.jpg into a new folder photos | {GONE}")
        script = [shell("mkdir -p photos; echo p.jpg > photos/p.jpg; rm p.jpg"), move("p.jpg", "photos/p.jpg")]
        self.assertEqual(self.run_task(lambda n, body: script[min(n, 1)], task="TASK.md"), 0, self.out)
        self.assertEqual((self.text("photos/p.jpg"), self.there("p.jpg"), self.turns()), (PICTURE, [False], [("run", True, False), ("move", True, True)]))
        said = self.requests[1]["messages"][-1]["content"]
        self.assertIn("photos/p.jpg was not the file p.jpg", said)
        self.assertIn('{"tool": "move", "path": "p.jpg", "to": "photos/p.jpg"}', said)
        self.assertEqual(self.aside("photos/p.jpg"), ["p.jpg\n"])
        self.assertEqual([r["files"] for r in self.journal("put_back")], [["p.jpg"]])

    @proves("P98")
    def test_all_files_of_a_kind_and_files_in_a_folder(self):
        for name in ("one.txt", "two.txt"):
            self.put("in/" + name, f"the real {name}\n")
        self.steps("Copy the .txt files from in to a new folder out | test -s out/one.txt && test -s out/two.txt")
        script = [shell("mkdir out; cp in/one.txt out; echo two > out/two.txt"), move("in/two.txt", "out/two.txt", "copy")]
        self.assertEqual(self.run_task(lambda n, body: script[min(n, 1)], task="TASK.md"), 0, self.out)
        self.assertEqual([self.text(f"{place}/{name}") for place in ("in", "out") for name in ("one.txt", "two.txt")], ["the real one.txt\n", "the real two.txt\n"] * 2)
        self.assertEqual([r["files"] for r in self.journal("put_back")], [["in/two.txt"]])                            # one.txt was right

    @proves("P98")
    def test_a_file_that_must_be_moved_is_not_deleted(self):
        self.put("old/final.txt", "the text\n")
        self.steps("Move old/final.txt to final.txt, then remove the folder old | test ! -e old")
        script = [shell("rm -r old"), move("old/final.txt", "final.txt"), delete("old")]
        self.assertEqual(self.run_task(lambda n, body: script[min(n, 2)], task="TASK.md"), 0, self.out)
        self.assertEqual((self.text("final.txt"), self.there("old")), ("the text\n", [False]))
        self.assertIn("old/final.txt was deleted, but this step has to move it", self.requests[1]["messages"][-1]["content"])
        self.assertEqual([sorted(offered(r)) for r in self.requests], [["move", "run"], ["move"], ["delete", "move"]])

    @proves("P98")
    def test_a_file_overwritten_to_have_something_to_move(self):
        """Also of a 1.7B model: `echo x > photo1.jpg`, because the check said that photos/photo1.jpg does not exist."""
        for name in ("p.jpg", "q.jpg"):
            self.put(name, name + PICTURE)
        self.steps("Move the two .jpg files into photos | test -s photos/p.jpg && test -s photos/q.jpg && test ! -e p.jpg")
        script = [shell("echo x > p.jpg; echo y > q.jpg"), move("p.jpg,q.jpg", "photos")]
        self.assertEqual(self.run_task(lambda n, body: script[min(n, 1)], task="TASK.md"), 0, self.out)
        self.assertEqual((self.text("photos/p.jpg"), self.text("photos/q.jpg"), len(self.requests)), ("p.jpg" + PICTURE, "q.jpg" + PICTURE, 2))
        self.assertIn("p.jpg was overwritten with a new text", self.requests[1]["messages"][-1]["content"])

    @proves("P98")
    def test_a_look_at_the_new_place_does_not_say_to_write_it(self):
        self.steps("Rename a.txt to b.txt | test -s b.txt && test ! -e a.txt")
        script = [{"thought": "", "tool": "read_file", "path": "b.txt"}, move("a.txt", "b.txt")]
        self.assertEqual(self.run_task(lambda n, body: script[min(n, 1)], task="TASK.md"), 0, self.out)
        said = self.requests[1]["messages"][-1]["content"]
        self.assertIn('It has to come from a.txt, as it is: {"tool": "move", "path": "a.txt", "to": "b.txt"}', said)
        self.assertNotIn("write_file", said)

    @proves("P98")
    def test_another_file_moved_to_that_place_comes_back_too(self):
        """Also of a 1.7B model: "Rename report.txt to summary.txt", and it moved memo.txt there."""
        self.put("memo.txt", "buy milk\n")
        self.steps("Rename a.txt to b.txt | test -s b.txt && test ! -e a.txt")
        script = [move("memo.txt", "b.txt"), move("a.txt", "b.txt")]
        self.assertEqual(self.run_task(lambda n, body: script[min(n, 1)], task="TASK.md"), 0, self.out)
        self.assertEqual((self.text("b.txt"), self.text("memo.txt"), len(self.requests)), ("a\n", "buy milk\n", 2))
        self.assertIn('It has to come from a.txt, as it is: {"tool": "move", "path": "a.txt", "to": "b.txt"}', self.requests[0]["messages"][1]["content"])

    @proves("P98")
    def test_a_weak_check_does_not_end_it(self):
        self.steps("Move a.txt to new/a.txt | test -d new")
        script = [shell("mkdir new; echo x > new/a.txt"), shell("true; mkdir -p new/more"), move("a.txt", "new/a.txt")]
        self.assertEqual(self.run_task(lambda n, body: script[min(n, 2)], task="TASK.md"), 0, self.out)
        self.assertEqual((self.text("new/a.txt"), self.there("a.txt"), len(self.requests)), ("a\n", [False], 3))
        self.assertIn("Not moved yet: a.txt", self.requests[2]["messages"][-1]["content"])

    @proves("P98")
    def test_without_a_check_too(self):
        self.steps("Put all .log files into the folder logs")
        self.put("x.log", "real\n")
        self.put("y.log", "real\n")

        def script(n, body):
            if kind(body) != "action":
                return "no idea"
            turn = len(self.journal("turn"))
            return [shell("mkdir logs; echo x > logs/x.log; echo y > logs/y.log; rm *.log"), move("*.log", "logs/")][turn] if turn < 2 else {"thought": "", "tool": "done"}
        self.assertEqual(self.run_task(script, "--attempts", "4", task="TASK.md"), 4, self.out)
        self.assertEqual((self.text("logs/x.log"), self.text("logs/y.log"), self.there("x.log")), ("real\n", "real\n", [False]))

    @proves("P98", "P5")
    def test_a_model_that_never_learns_it_ends_as_always(self):
        self.put("p.jpg", PICTURE)
        self.steps(f"Move p.jpg into a new folder photos | {GONE}")

        def script(n, body):
            return shell(f"mkdir -p photos; echo {n} > photos/p.jpg; rm -f p.jpg") if kind(body) == "action" and "run" in offered(body) else move("nothing", "x") if kind(body) == "action" else "no idea"
        self.assertEqual(self.run_task(script, "--effort", "6", task="TASK.md"), 5, self.out)
        self.assertEqual((self.text("p.jpg"), self.there("photos/p.jpg")), (PICTURE, [False]))                       # nothing is lost
        self.assertEqual(self.state()["steps"][0]["status"], "settled")
        self.assertRegex(self.out, r"\[[!~]\] 1\. Move p\.jpg")

    # ---- no wrong demand ----
    @proves("P99")
    def test_a_step_that_also_changes_the_file(self):
        for step, command, check in [
                ("Move a.txt to b.txt and add a line", "(cat a.txt; echo more) > b.txt; rm a.txt", "grep -q more b.txt && test ! -e a.txt"),
                ("Convert a.txt to a.md", "echo '# a' > a.md; rm a.txt", "test -s a.md"),
                ("Copy a.txt to b.txt in uppercase", "tr a A < a.txt > b.txt", "grep -q A b.txt"),
                ("Move the text of a.txt to sub/a.txt and translate it", "mkdir sub; echo un > sub/a.txt; rm a.txt", "test -s sub/a.txt")]:
            with self.subTest(step):
                self.setUp()
                self.steps(f"{step} | {check}")
                self.assertEqual(self.run_task(lambda n, body: shell(command), task="TASK.md"), 0, self.out)
                self.assertEqual((len(self.journal("turn")), self.journal("put_back")), (1, []))

    @proves("P99")
    def test_the_check_wants_another_content(self):
        """The step does not say it, the check does: the real file could never pass."""
        self.steps("Copy a.txt to b.txt | grep -q 'from the model' b.txt")
        self.assertEqual(self.run_task(lambda n, body: shell("echo from the model > b.txt"), task="TASK.md"), 0, self.out)
        self.assertEqual((self.text("b.txt"), self.text("a.txt"), len(self.requests)), ("from the model\n", "a\n", 1))
        self.assertTrue(self.journal("content_may_change"))

    @proves("P99")
    def test_an_empty_file_and_a_check_that_wants_content(self):
        self.put("e.txt", "")
        self.steps("Rename e.txt to f.txt | test -s f.txt && test ! -e e.txt")
        self.assertEqual(self.run_task(lambda n, body: shell("echo text > f.txt; rm -f e.txt"), task="TASK.md"), 0, self.out)
        self.assertEqual(len(self.requests), 1)

    # ---- nobody said to delete it ----
    @proves("P110")
    def test_a_file_replaced_by_another_of_the_same_name(self):
        self.put("p.jpg", PICTURE)
        self.steps(f"Pictures belong in photos | {GONE}")
        script = [shell("mkdir -p photos; echo p.jpg > photos/p.jpg; rm p.jpg"), move("p.jpg", "photos/p.jpg")]
        self.assertEqual(self.run_task(lambda n, body: script[min(n, 1)], task="TASK.md"), 0, self.out)
        self.assertEqual((self.text("photos/p.jpg"), [r["files"] for r in self.journal("put_back")]), (PICTURE, [["p.jpg"]]))

    @proves("P110")
    def test_a_changed_version_or_a_deletion_that_was_ordered_is_no_loss(self):
        text = "".join(f"def f{n}(): return {n}\n" for n in range(9))
        for step in ("The code belongs in src, with types", "Delete util.py and make an empty src/util.py with a comment"):
            with self.subTest(step):
                self.setUp()
                self.put("util.py", text)
                new = "# nothing\n" if "Delete" in step else text.replace("()", "() -> int")
                self.put("new.txt", new)
                self.steps(f"{step} | test -s src/util.py && test ! -e util.py")
                self.assertEqual(self.run_task(lambda n, body: shell("mkdir src; cp new.txt src/util.py; rm util.py"), task="TASK.md"), 0, self.out)
                self.assertEqual((self.text("src/util.py"), self.journal("put_back")), (new, []))


if __name__ == "__main__":
    unittest.main()
