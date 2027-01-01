"""Files that are only moved, renamed or copied arrive as they were: no text of the model takes their place."""
import json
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
        self.asks_first()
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
        self.asks_first()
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
    def test_what_is_to_be_left_out_of_the_copy_does_not_come_back(self):
        """"Do not include the password" was taken for words that change nothing: the right copy, without it, went away, the model was told to
        copy the file as it is, and the run ended as SUCCESS with the password in the public file."""
        for more in ("Do not include the password.", "Leave the password out.", "Never include the password.", "Keep the password out of it.", "Nothing secret may be in there."):
            with self.subTest(more):
                self.setUp()
                self.put("app.conf", "port = 80\npassword = hunter2\n")
                self.steps(f"Copy app.conf to public.conf. {more} | test -s public.conf")
                script = lambda n, body: move("app.conf", "public.conf", "copy") if "The real file is back" in str(body["messages"]) else shell("grep -v password app.conf > public.conf")
                self.assertEqual(self.run_task(script, task="TASK.md"), 0, self.out)
                self.assertEqual((self.text("public.conf"), self.journal("put_back")), ("port = 80\n", []))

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
        self.asks_first()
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

    # ---- moved, and something added ----
    MEMO = "buy milk\ncall Ann at 5\n"
    ADDS = "Move memo.txt to todo.txt and add the line: buy tea | grep -q 'buy tea' todo.txt && test ! -e memo.txt"

    @proves("P111")
    def test_the_old_text_stays_when_something_is_added(self):
        """What a 1.7B model did: a new todo.txt with only the new line. The check was content."""
        self.put("memo.txt", self.MEMO)
        self.steps(self.ADDS)
        script = [shell("echo buy tea > todo.txt; rm memo.txt"), move("memo.txt", "todo.txt"), shell("echo buy tea >> todo.txt")]
        self.assertEqual(self.run_task(lambda n, body: script[min(n, 2)], task="TASK.md"), 0, self.out)
        self.assertEqual((self.text("todo.txt"), self.there("memo.txt"), len(self.requests)), (self.MEMO + "buy tea\n", [False], 3))
        said = self.requests[1]["messages"][-1]["content"]
        self.assertIn("todo.txt did not have the old text of memo.txt in it any more", said)
        self.assertIn('{"tool": "move", "path": "memo.txt", "to": "todo.txt"}', said)
        self.assertIn("After that, add to it", said)
        self.assertEqual(self.aside("todo.txt"), ["buy tea\n"])
        self.assertNotIn("LOST?", self.out)

    @proves("P111")
    def test_any_way_that_keeps_the_old_text_is_right(self):
        for command in ("mv memo.txt todo.txt; echo buy tea >> todo.txt", "echo buy tea >> memo.txt; mv memo.txt todo.txt",
                        "(echo buy tea; sed 's/^/- /' memo.txt) > todo.txt; rm memo.txt", "printf 'buy milk\\ncall Ann at 5\\nbuy tea' > todo.txt; rm memo.txt"):
            with self.subTest(command):
                self.setUp()
                self.put("memo.txt", self.MEMO)
                self.steps(self.ADDS)
                self.assertEqual(self.run_task(lambda n, body: shell(command), task="TASK.md"), 0, self.out)
                self.assertEqual((len(self.requests), self.journal("put_back")), (1, []))

    @proves("P111", "P99")
    def test_the_check_cannot_be_passed_with_the_old_text(self):
        self.put("memo.txt", self.MEMO)
        self.steps("Move memo.txt to todo.txt and add the line: buy tea | test \"$(cat todo.txt)\" = 'buy tea'")
        self.assertEqual(self.run_task(lambda n, body: shell("echo buy tea > todo.txt; rm memo.txt"), task="TASK.md"), 0, self.out)
        self.assertEqual((len(self.requests), len(self.journal("content_may_change"))), (1, 1))

    @proves("P111", "P5")
    def test_a_model_that_never_keeps_the_old_text_ends_as_always(self):
        self.put("memo.txt", self.MEMO)
        self.steps(self.ADDS)

        def script(n, body):
            return shell(f"echo buy tea {n} > todo.txt; rm -f memo.txt") if kind(body) == "action" and "run" in offered(body) else move("nothing", "x") if kind(body) == "action" else "no idea"
        self.assertEqual(self.run_task(script, "--effort", "6", task="TASK.md"), 5, self.out)
        self.assertEqual(self.text("memo.txt"), self.MEMO)

    # ---- the report names what is lost ----
    def lost(self):
        return [line.split()[1] for line in self.out.splitlines() if line.startswith("  LOST?")]

    @proves("P112")
    def test_the_report_names_what_is_nowhere_any_more(self):
        self.asks_first()
        self.put("notes.txt", "one long story\nabout a cat\n")
        self.put("p.jpg", PICTURE)
        self.put("list.txt", "red\ngreen\nblue\n")
        self.assertEqual(self.run_task(lambda n, body: shell("echo ok > out.txt; rm notes.txt; echo png > p.jpg; echo black >> list.txt; mkdir sub; mv a.txt sub")), 0, self.out)
        self.assertEqual(self.lost(), ["notes.txt", "p.jpg"], self.out)
        self.assertIn("LOST? notes.txt is gone, and most of its content is nowhere else. No step says to delete it. As it was: .untildone/original/files/notes.txt\n", self.out)
        self.assertEqual(self.text(".untildone/original/files/notes.txt"), "one long story\nabout a cat\n")
        self.assertEqual(self.requests[0]["messages"][0]["content"].count("LOST"), 0)
        lost = json.loads(self.start("status", "--json").communicate()[0])["lost"]
        self.assertEqual([(row["name"], row["gone"], row["copy"]) for row in lost], [(name, name == "notes.txt", ".untildone/original/files/" + name) for name in ("notes.txt", "p.jpg")])

    @proves("P112")
    def test_what_a_step_said_to_delete_is_not_named(self):
        for name in ("a.tmp", "old/x.txt", "poem.txt", "keep.txt"):
            self.put(name, f"the text of {name}, which is long enough\n")
        self.steps("Delete a.tmp and remove the folder old | test ! -e a.tmp && test ! -e old", "Translate poem.txt to Japanese | grep -q 詩 poem.txt")
        self.assertEqual(self.run_task(lambda n, body: shell("rm -r a.tmp old keep.txt; echo 詩 > poem.txt"), task="TASK.md"), 0, self.out)
        self.assertEqual(self.lost(), ["keep.txt"], self.out)

    @proves("P112")
    def test_at_most_ten_are_named_and_none_when_nothing_is_lost(self):
        self.asks_first()
        self.assertEqual(self.run_task(lambda n, body: shell("echo ok > out.txt; echo more >> a.txt")), 0, self.out)
        self.assertEqual(self.lost(), [], self.out)
        self.setUp()
        for n in range(13):
            self.put(f"f{n:02}.txt", f"number {n} of many files\n")
        self.assertEqual(self.run_task(lambda n, body: shell("echo ok > out.txt; rm f*.txt")), 0, self.out)
        self.assertEqual(self.lost(), [f"f{n:02}.txt" for n in range(10)] + ["and"], self.out)
        self.assertIn("LOST? and 3 more, all kept in .untildone/original/files", self.out)


if __name__ == "__main__":
    unittest.main()
