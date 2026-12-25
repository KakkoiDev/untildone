"""Help with TASK.md: `draft` writes one from a goal, `check` tries one before you leave it alone for the night."""
import re
import tempfile

from .task import Store, parse_markdown
from .worker import Worker, judge
from .workspace import Workspace

BLANK = """# Say here what you want, in one or two sentences

Anything the model should know goes here: names, formats, what to leave alone.

## Steps
- [ ] Write hello.py that prints Hello
  check: `python3 hello.py | grep -q Hello`
- [ ] Write README.md that explains how to run it
  check: `grep -q hello.py README.md`
"""

ONLY_EXISTS = re.compile(r"^\s*(test|\[)\s+-[efs]\s+\S+\s*\]?\s*$")


def markdown(goal, steps):
    title, _, rest = goal.strip().partition("\n")
    rows = ["# " + title] + (["", rest.strip()] if rest.strip() else []) + ["", "## Steps"]
    for step in steps:
        rows.append("- [ ] " + " ".join(step["text"].split()))
        if step.get("check"):
            rows.append(f"  check: `{step['check']}`")
    return "\n".join(rows) + "\n"


def draft(root, goal, client, cfg, say):
    """The model splits the goal into steps and proposes a check for each. Nothing of the task itself is done."""
    with tempfile.TemporaryDirectory() as temp:
        store = Store(temp)
        store.create(goal, [], [], cfg)
        worker = Worker(store, Workspace(root), client, cfg)
        worker.plan()
        for step in store.state["steps"]:
            if not step["check"]:
                worker.make_check(step)
            say(f"  {step['id']}. {step['text']}\n     check: {step['check'] or '(no usable proposal; add one, or leave it to the run)'}")
        return markdown(goal, store.state["steps"])


def check(root, text, say, seconds=60):
    """Try every check as the files are now. Returns the number of problems."""
    goal, steps = parse_markdown(text)
    space, problems = Workspace(root), 0
    if not steps:
        say("No steps found: the whole text is one goal, and the model will plan the steps itself.\n"
            "Steps are list items under a line `## Steps`, or items that start with `- [ ]`.")
        return 0 if goal else 1
    if not goal:
        say("note: there is no goal above the steps; one sentence of context helps the model")
    for n, step in enumerate(steps, 1):
        say(f"{n}. {step['text'].splitlines()[0]}")
        if not step["check"]:
            say("   no check: the model will propose one")
            continue
        say(f"   check: {step['check']}")
        reason = judge(space, step["check"], seconds)
        if reason:
            problems += 1
            say(f"   PROBLEM: {reason}")
        elif ONLY_EXISTS.match(step["check"]):
            say("   ok, but weak: it only proves that the file is there")
        else:
            say("   ok: it runs, and fails now as it should")
    say(f"{len(steps)} steps, " + (f"{problems} with a problem" if problems else "ready to run"))
    return problems
