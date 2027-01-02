# Less doubt: the recipe

A thinking model can go round in circles: "wait", "hmm", "let me check again", and then no action. This page says what can be done about it
in the model itself, what was measured, and how to do it again. **The aim is less useless doubt, not short thinking.** A doubt that finds
a mistake is worth its time.

## What it costs

In four runs of the project `library` with Flint 1.1, in 42 of 110 turns the model only looked at something after a thought that ran to the limit of
2,000 tokens. That took 32 of 70 minutes. In one of them it read the same test again for 9 minutes; the test contradicted itself.
**So first look whether the doubt is right.** That time it was, and the fix was in the harness.

## Four ways, from the easiest to the deepest

| | Way | Changes | State for Flint 1.1 |
|---|---|---|---|
| 1 | Close the thought after N tokens | nothing in the model | in use |
| 2 | Make doubt words less likely | the choice of the next word | 15% on short questions, nothing in long work; not in use |
| 3 | Take the direction of doubt out of the inner state | the state while it runs | built; at 0.06 a third less thinking in single turns, but the library project failed with it; not in use |
| 4 | Write that direction into the weights | the weights | not tried |

### What was measured for Flint 1.1

22 short questions (sums, code, knowledge, instructions), one run each, on 2026-12-08 and 09, llama.cpp:

| | Right | Thinking, characters | Less thinking | Seconds for one |
|---|---|---|---|---|
| As it is | 21 of 22 | 299,895 | | 63.6 |
| Doubt words 3 lower | 21 of 22 | 253,563 | 15% | 53.9 |
| Closed at 4,000 tokens | 22 of 22 | 146,858 | 51% | 31.8 |
| Closed at 2,000 tokens | 21 of 22 | 87,456 | 71% | 20.3 |
| Closed at 1,000 tokens | 20 of 22 | 51,593 | 83% | 27.3 |
| Asked to be concise | 19 of 22 | 256,310 | 15% | 56.4 |
| No thinking | 19 of 22 | 682 | 100% | 15.3 |

One run of 22 questions cannot tell 21 from 20 or 22. Ways 1 and 2 together have not been measured. In two other models the doubt words did not
help: TwIL-8B thought 5% more and LFM2.5-8B 56% more, with as many right answers.

## Recipe 1: close the thought

```bash
llama-server ... --reasoning-budget 2000 --reasoning-budget-message $'\n\nI have thought enough; time to act.\n'
```

## Recipe 2: doubt words 3 lower

The numbers are those of Flint 1.1. Ask the server for those of another model: `curl URL/tokenize -d '{"content": " Hmm"}'`. A word with a space
before it is another token than one without.

| Word | Token |
|---|---|
| `Wait` | 16963 |
| ` Wait` | 19914 |
| ` Hmm` | 77976 |
| ` Alternatively` | 28127 |

```bash
llama-server ... --logit-bias 16963-3 --logit-bias 19914-3 --logit-bias 77976-3 --logit-bias 28127-3
```

It was measured with `logit_bias` in each request, which does the same; the form for the command line is from the help of the server and has not been
run yet. It also holds these words back in what the model writes into files.

**In long work it did not help.** In 8 stuck moments of bigger projects, with thinking closed at 2,000 tokens, the thoughts were not shorter (11,227 tokens against
10,193): 95 doubt words instead of 154, and as many thoughts at the limit. The 15% above are from short questions without that limit. So it is not in use.

## Recipe 3: the direction of doubt

The idea: a model's inner state while it doubts differs from the state while it decides. The mean difference is a direction. Weakening it makes
the model decide sooner. It has a strength, so there can be several settings of it.

**Done for Inkling 2 Mini** (repository colibri-poc, which is agentbench, 2026-12-04):

1. Its own thoughts from bench runs were cut into sentences and sorted by how they begin: deliberating ("Hmm", "Wait", "Actually", "Let me check", a
   question) and acting ("Now", "Next", "I'll", "Let me write"). 23,600 against 9,700.
2. They were run through the model, and the state after layer 18 was kept for each word of them.
3. The direction is the mean of the first kind less the mean of the second, made one long (`benches/general/steer_build.py`).
4. While the model runs, what points in that direction is taken out of the state, times a strength (`STEER_ALPHA`, 1 as it is); what points
   the other way stays (`benches/general/variants/steer.py`).

It passed a quick check, 12 of 12 questions where the model as it is had 11. No larger test was found. **It fits only that model.**

**Built for Flint 1.1** (pairs 2026-12-29, direction and first test 2026-12-31, in `~/.local/share/untildone-bench/steer` on the owner's Mac):

1. `mine.py` collected its paragraphs of doubt and of decision, without those about the bench tasks. `pairs.py` made 256 pairs of equal length, and 60 more to test with.
2. Build the direction. It needs the whole model in memory, so no other model may run:

   ```bash
   llama-cvector-generator -m flint-1.1.gguf --positive-file positive.txt --negative-file negative.txt --method mean -ngl 99 -o doubt.gguf
   ```

   `positive.txt` holds the decisions, so adding the direction means more decision.
3. Host it with a strength, in the middle layers:

   ```bash
   llama-server ... --control-vector-scaled doubt.gguf:0.06 --control-vector-layer-range 14 32
   ```

   This adds the same amount for each word. The way of Inkling takes out only what is there, which is gentler.
4. Find the strength. For Flint it is a matter of hundredths:

   | Strength | Short questions right | Thinking in 8 stuck moments | Actions that write |
   |---|---|---|---|
   | 0 | 12 of 12 | 10,974 tokens | 5 of 8 |
   | 0.06 | 12 of 12 | 7,458 | 6 of 8 |
   | 0.09 | 11 of 12 | 7,171 | 6 of 8 |
   | 0.15 and more | broken | | |

5. Try the strength in whole projects. At 0.06 the library project failed after 60 minutes: thoughts 62 percent shorter, 44 turns that changed something, and the example never right. Without it the example was right after 7.4 minutes (one run each, `docs/EXPERIMENTS.md`). No strength has passed, so none has a name.

## Recipe 4: into the weights

The direction can be taken out of the matrices that write into the state. Then every server can host the model, without an option. Not tried, and
only worth it when a strength of recipe 3 has passed.

## How overthinking is seen

- `python3 bench/overthinking.py [--steps] FOLDER...` reads the records of finished or running projects, in a second and without a model.
- The share of thinking is not the sign: it is about 80 percent in good runs too. The signs are many turns in a row without a change, and the same
  files looked at again. An interpreter that took 58 minutes had 27 such turns in a row in one step, and 14 minutes went into files it had seen.
- It does not say whether the work is right. The library project with the direction of doubt at 0.06 thought least of all (33 percent) and changed
  something in most of its turns, and it failed.

## How a setting is judged

- The same tasks with it and without it, more than one run.
- **Finished, working programs come first.** Then minutes, and thoughts that ran to the limit.
- False `SUCCESS` is counted. A setting that brings one more is refused: with too little doubt a model says "done" sooner.
- `benches/doubt_meter.py` in colibri-poc tells useless doubts (guessing, checking again what is settled) from useful ones.
- The tasks of the test are not among the thoughts that the direction was made from.

## Does a longer thought pay? (2 January 2027)

From 16 kept runs of projects in several files with Flint: the 490 turns that ended in a command or a look, by the length of the thought before it.

| Thought (tokens) | Turns | Changed a file | Step passed | Minutes | Minutes for each pass |
|---|---|---|---|---|---|
| under 150 | 112 | 4 % | 1 % | 8 | 8.2 |
| 150 to 400 | 54 | 15 % | 9 % | 10 | **2.0** |
| 400 to 800 | 52 | 25 % | 12 % | 14 | **2.4** |
| 800 to 1400 | 53 | 15 % | 9 % | 25 | 5.0 |
| 1400 to 2000 | 35 | 11 % | 3 % | 23 | 23.4 |
| to the limit of 2000 | 145 | 9 % | 6 % | **117** | 14.6 |

The best thoughts have 150 to 800 tokens. 180 of 490 turns thought longer than 1,400, took 140 of 197 minutes, and were six to ten times as dear for each step that passed. No thought at all
is no answer either. This is what was seen and no experiment: a hard moment makes a long thought, and a shorter limit may only cut it off earlier. The replay test sends the same moments
with different limits and decides it. Files that were written are not in the table, because their text and the thought are counted together.

## What papers say (looked up on 2 January 2027, from search summaries, not checked by us)

| Way | Claim | Source |
|---|---|---|
| Stop when the model itself is nearly ready to end the thought | the best possible stop: 72 % fewer tokens, 8 % more right (with hindsight, a ceiling) | ThinkBrake, arXiv 2510.00546 |
| Try an answer where the thought turns ("Wait"), stop when it is sure | 19 to 80 % shorter, 0.3 to 5 % more right | DEER, arXiv 2504.15895 |
| Hold back words of doubt only while the model is sure | shorter with little loss, models of 4B to 32B | CGRS, arXiv 2508.05337 |
| A very small limit before each tool call | best at 8 to 16 tokens of 0 to 512; single function calls, no programming | arXiv 2604.02155 |
| Smaller limits for code | often harmless on ordinary tasks, rarely on hard ones | arXiv 2511.05874 |
| Train on short right thoughts (SFT), then on pairs short/long (DPO) | SFT alone loses accuracy, DPO after it brings it back | arXiv 2509.05226; also 2505.18440, 2508.10164 |

Common to all: a limit that depends on the state beats one fixed number, and training shortens most but costs most.

## A talk with Flint (2 January 2027)

The owner asked for a conversation: what makes it think on when it could act? It said: "I treat thinking as the task", "I do not have a stopping rule", and it wrote a message to itself
("Act now. The check decides. ..."). Then the first two questions were asked again, three times with that message at the end and three times without (one of them the first talk):

| | Thoughts at the limit of 2,000 tokens | Of the thought, copied from the prompt |
|---|---|---|
| without the message | 6 of 6 | 11 to 25 % |
| with the message | 6 of 6 | 38 to 64 % |

**The message made nothing shorter.** Flint quoted it again and again and asked itself what it meant here. With it, the last, easy question took 22.7 seconds and not 13.0 (once each).
In these thoughts much is no doubt about the answer but reading the prompt again: "Let me parse this", who is speaking, the whole question quoted, the conditions as a list. If that holds in real
work too, each further rule in the prompt makes the thought longer. A conversation has no check and no file, so this message was not made for it: the 16 moments of the replay test decide about it.
Records: `bench/history/flint-talk`.

### What the thoughts in real work consist of

The talk misled: in the kept runs of `hours` thoughts are made of other things. By the beginnings of their sentences 52 % is work on code, 7 % doubt, 4 % reading the prompt again, 2 % decision.
200 thoughts ran to the limit: 37 % of their words stand in the prompt (code and examples too), 22 % say again what the same thought said before, 22 % what an earlier thought of the run said.
Read in full, one of them drafts the whole program line by line, works out the outputs of LATER steps by hand, and is cut off in the middle of a function; then the file is written from the start.
Of the 200, 77 (38 %) write at least three lines of code, from 41 % of the thought on; 52 (26 %) speak of other or later steps. So there is no single cause: drafting a program in the head
is the largest that we can see, then the sums of the examples and of later steps, then saying the same again. Words of doubt are the smallest part, which fits that taking out the direction of
doubt did not help.

## What came of it (3 January 2027)

Words did not shorten a thought and the direction did not make a project better. What did: closing the thought at 1,000 tokens, and asking for one only
when the work does not get on or a change missed (the rules `thinks-when-stuck` and `thinks-after-a-miss`). In a project of four steps thinking fell from
80 % of what the model wrote to 37 %, and the time from 12 to 30 minutes to about 3. The whole list of what was tried, with the failures, is in
[HANDOFF.md](HANDOFF.md), section 3; the three studies behind it are in [thinking/](thinking/).
