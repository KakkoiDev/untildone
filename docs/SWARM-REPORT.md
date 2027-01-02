# What the swarms of agents fixed, and what they left behind (1 and 2 January 2027)

Groups of agents looked for bugs in untildone and repaired them. They found real ones. They also made untildone much bigger and harder to understand,
and left many things lying about. All numbers are from the repository on the evening of 2 January; commits of the swarms and of the agent that led them are
counted together, because both are marked with a model's name only.

## The swarms

| Swarm | Who | Looked at |
|---|---|---|
| Forty agents, on the Mac | 10, then 10 each of three sizes of model | everything, without a real model |
| Twenty agents, on the Mac | Sonnet, one area each, and one review of the design | verdicts, queue, kills, screen, `rework`, other languages |
| Fifty agents, in the cloud | asked for to find all bugs | one area each |
| One hundred agents, in the cloud | 50 worked with Claude Haiku in place of Flint, 50 Opus looked for bugs | the 50 small apps and the big projects in steps |
| The night agents and some smaller groups | Opus and Sonnet | queues of ten projects with trouble, single bugs |

The entries with questions, set-ups and results are in [EXPERIMENTS.md](EXPERIMENTS.md).

## What they fixed

- **False `SUCCESS`**, the worst result there is: at least 17 ways to it are recorded in the entries of the first two swarms. Examples: a program that was never written; a web server
  with a wrong answer; a program that waits and prints a typed answer; a check whose expected answer the model could change.
- **Right work called wrong:** the example of the interpreter shows refusals that end with an error, and no right program could pass that check. 210 turns
  were lost in each such run. Only many runs of the same project showed that it was the harness and not the model.
- **Lost or damaged work:** a person's file left overwritten after a stop; a file rewritten by a model that had not been shown it.
- **Security:** keys of the terminal were in reach of the commands of the model.
- **Runs that go past their limit**, queues, kills, the screen, the help.
- **Tests:** each repair had to come with a test that failed before. The contract grew to 1258 tests that passed at `96a4f5af`.

## What they left behind

| What | Before (31 December, end of day) | Now |
|---|---|---|
| Rules with a switch | 108 | **254** |
| Promises in SPEC.md | 216 | 466 |
| Files in the repository | 2204 | 2739 |
| Lines added and removed | | 48,558 and 2,482 |
| Commits in the two days | | 924, of which 747 changed the program |
| Commits that changed the list of rules | | 138 |
| Branches `swarm/*` on GitHub | 0 | **177**, deleted in the evening |

- **Rules.** Nearly each failure got a rule of its own, and nearly none was measured alone with a real model. They repeat and contradict each other: see [RULE-GROUPS.md](RULE-GROUPS.md).
- **For one line removed about twenty were added.** The swarms were told to repair and to test, not to simplify. That was a mistake in the order, not of the agents.
- **Branches.** All 177 were compared with `blood` on 2 January, in the evening, and then deleted. Of 714 commits that were not there as they are, 570 were there under the same title, 94 had
  only results or texts, and 50 were looked at one by one, with their own tests run on the version of the day. Three repairs had been missed or taken in part only, though it had been
  said that all were taken: a file of a person called `build`, `dist` or `target` was not among the saved originals; a change to such a file between two runs was not seen; and a check in a
  code block that is never closed became the command `bash`, which always passes. They are in now. Results: `bench/history/swarm`.
- **Files of the work itself.** Most of the 244 new files in `bench/cases-parts` are examples, expected answers and solutions of the big projects, and are wanted. The journals of the swarm are on
  its branches, not in `blood` or `main`. About 720 MB of copies are in the temporary folder of the session on the Mac.

## What went wrong while they worked

- The tests of one agent reached the owner's Ollama server and loaded a 40B model; the model server of the bench broke in the same minute. Tests now get a dead address.
- Two repairs were each right alone, and the merged whole did not build.
- Eight agents of the night were stopped from outside with everything unpushed and had to begin again.
- Tests that wait for real time failed when many ran at once, and had to be made sturdier.

## Was it worth it?

For finding bugs, yes: above all the ways to a false `SUCCESS`, and the check that nobody could pass. For the quality of the code, no: a pile of repairs is not a design. Nobody knows
today which of the 146 rules added since help Flint, and that is being measured now.

## What follows from it

1. No new rules, but for a false `SUCCESS`, a hang or lost work.
2. The groups are measured with Flint, those that help are fused, and the rest is switched off ([RULE-GROUPS.md](RULE-GROUPS.md)).
3. An agent that repairs is asked first to correct or remove what is there. Adding is the last choice.
4. Fewer agents at once, and no more than can be read and tested before the next come.
5. Each agent pushes early, and its branch goes as soon as its work is taken.
6. "All repairs are taken" is said after the tests of each have run on the merged version, and not before.
