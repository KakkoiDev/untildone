# Think short and decide: theory, published techniques, experiments

Written 2027-01-03. Web research and local notes only; no model was run and no server was contacted.
It goes beyond `docs/DOUBT.md` (budget, doubt words −3, doubt direction) and does not repeat it.
"Opened" means I read the page through the fetch tool (a small model summarised it for me, so a number is as the page gave it,
not re-derived). "Abstract only" means the details were not on the page I opened. "Not opened" means from memory.

## 0. Three facts about the local setup that change the experiments

1. **The harness starts every step at temperature 0.2** (`internal/cli/run.go:63`, `Temperature: 0.2`; +0.2 per attempt, +0.25 per bad
   turn, idle heat, up to 1.2 in `internal/worker/attempt.go:69,190`). The thought and the action share this value. The strongest
   paper on loops (Pipis et al., below) finds loops mostly at low temperature, and most in small and distilled models.
2. **The installed llama-server (0.6.0, build 11429) has more than the harness uses.** Found in the binary and in the help:
   `reasoning_control` with `POST /v1/chat/completions/control` (end a running thought from outside), prefill of the last assistant
   message (`--prefill-assistant`, default on; since b9133 also for reasoning models, PR #22727: a last assistant message with
   `reasoning_content` and no `content` is "mid reasoning" and the model continues inside the thought), `top_n_sigma`, DRY, `adaptive_p`,
   `grammar_lazy`, `continue_final_message`, `POST /apply-template`, `return_tokens`. GBNF can name a special token (`<think>`, `<[id]>`,
   `!<tok>`), and the JSON-schema converter keeps `maxLength` and the order of the properties.
3. **A bias is added before the temperature** (sampler chain as I remember it, not re-opened; ThinkBrake states the same equivalence:
   a bonus of τ·T on the logit equals a margin of τ in log-probability). So at T=0.2 a `logit_bias` of 3 acts like 15 nats.
   The trial "doubt words 3 lower" was close to a ban at base heat, and much weaker on hot turns. Give a bias as τ·T.

Not available: a control vector per request (README has none; it is server-wide), the soft warning and intro message of the budget
(PR #25961 is a draft; its one tester found mixed to negative results: Gemma4-26B 4/20 → 2/20 → 0/20 right).

## 1. Theory

### 1.1 Why they think long

- **Nothing in training charged for length.** Reasoning models are trained for right final answers (RL, or distilled from such a
  model). NoWait's authors argue that reflection is triggered at too low a threshold; Fan et al. show that the habit passes on
  through distillation. Both are the authors' readings, not proofs.
- **Where trained brevity sits, and why words do not reach it.** Lorup (Dec 2026) trained a concise sibling of a 9B model and
  swapped weights: the brevity travels with the MLP weights, it "changes the path, not the stop decision", and it is "not a stop
  switch". Adding 2 nats to the `</think>` logit of the parent changed nothing (22,025 against 22,039 tokens). By 8,192 tokens both
  models *had* the right answer on about 366 questions, but the concise one *delivered* 232 and the parent 144. Long thinking is
  late delivery of an answer that is already there.
- **The length is planned before the first word.** Sheng et al.: the activation at `<think>` predicts the number of reasoning
  tokens (r > 0.8); one direction carries it; steering it down raises the `</think>` logit; rescaling that logit directly was
  "unstable". So what is in front of the thought (prompt, earlier turns, a prefilled start) decides more than a nudge in the middle.
- **The thought listens to itself, not to the prompt.** Wu et al.: reasoning tokens attend mostly to the reasoning, little to
  reminders in the input; the same sentence put at the start of the thought works better. Yang et al.: models follow an
  injected thought and rarely recover from it. This is the likeliest reason why instructions in words changed nothing, and why
  earlier turns with short thoughts did.

### 1.2 Why more thinking is worse after a point

- Wang et al. (underthinking): wrong answers have 225 % more tokens and 418 % more thought switches; over 70 % of wrong responses
  contain a right thought that was left. Hassid et al.: for one question the shortest chain is up to 34.5 % more often right than the
  longest. Ghosal et al.: accuracy rises then falls (82.2 → 87.3 → 70.3 %) as thinking is stretched; the answer distribution gets
  noisier. Liu and Wang: the answer settles after about 60 % of the steps. DEER: about 75 % of samples had an early exit point with
  the right answer. ThinkBrake's oracle: stopping at the best sentence end would cut tool-use thinking by 89 % with higher accuracy.
- The owner's own numbers agree: best outcomes at 150 to 800 tokens, thoughts at the limit 6 times worse, and in 24 of 83 idle turns
  the thought already held the right repair.

### 1.3 Why they loop

- Pipis et al. (ICML 2026): loops come from errors in learning. When the step that makes progress is hard to tell from many others,
  its probability is spread thin and an easy restatement keeps its mass; greedy or cold decoding then picks the restatement again and
  again. Small models and distilled students loop far more than their teachers (at T=0: R1-distill 1.5B 76 %, 7B 49 %, 32B 37 %, the
  teacher 4 %); hard problems more than easy ones; repeated text raises the confidence in repeating. Temperature removes most loops
  but not the extra length.
- Circular Reasoning (Jan 2026): an impasse starts the loop, "But"/"Wait" are its pivots, attention to the most recent tokens keeps
  it going, and the *meaning* goes round 1,300 to 2,300 tokens before the words repeat.
- s1: suppressing the end of thinking too often also ends in loops.

### 1.4 What in a prompt lengthens the thought

- Lee et al.: distractors that *resemble* the question raise reasoning tokens and lower accuracy; the length of the input by
  itself does not; telling the model to ignore them barely helps. Kumar et al.: a decoy problem in the context multiplies reasoning
  tokens (up to 46 times in QA, up to 17 times in coding agents). Fan et al.: a question with a missing premise makes the reasoning
  much longer, where ordinary models say at once that it cannot be answered (the self-contradicting test in DOUBT.md is this case).
- The other way round: Rodionov et al.: long irrelevant context, or a task posed as a part of a bigger one, makes the reasoning up
  to 74 % *shorter*, with fewer self-checks. So the direction depends on whether the extra material looks like work to do.
- In agents: Cuadron et al. (SWE-bench): "analysis paralysis", "rogue actions", "premature disengagement"; more overthinking goes
  with fewer solved tasks.

### 1.5 Guesses of mine (not from a paper)

- "One more look" after a cut thought is the agent's form of what Koh et al. call spurious termination: the thought was closed
  from outside, the deliberation was not over, and it goes on in the only place left, a harmless action.
- The doubt direction at 0.06 failed because llama.cpp adds it at every position, also while the code is written. SEAL adds its
  vector only at the paragraph breaks inside the thought.
- "We need…" against "The issue…" is the visible end of the length plan of 1.1: the first words show which plan was made.

## 2. Techniques without training

| Technique | Source (opened unless said) | Effect reported | Fits llama.cpp how |
|---|---|---|---|
| Hard budget + closing sentence | s1, Muennighoff et al. 2025, https://arxiv.org/abs/2501.19393 | full control; telling the budget in the prompt controls 40–60 % only | in use |
| Bonus on `</think>` by margin | ThinkBrake, Song et al. 2025, https://arxiv.org/abs/2510.00546 | thinking −8 to −31 %; tool use Qwen3-4B 84.3 → 86.6, R1-7B 51.2 → 46.5; τ 0.1 to 2.5 | `logit_bias` on the end id, value τ·T (acts at every token, not only sentence ends) |
| Bonus on `</think>` scaled by peakedness | Liu & Wang 2025, https://arxiv.org/abs/2506.02536 | up to −40 % tokens; α ≥ 0.6 stops too early on hard tasks | only as a constant bias |
| Bonus on `</think>`, null result | Lorup 2026, https://arxiv.org/abs/2612.01699 | +2 nats: no change on 22k-token thoughts | warns: no cure for runs to the limit |
| Stop when the probed answer stays the same | Liu & Wang (k=10); Dynasor, Fu et al. 2024, https://arxiv.org/abs/2412.20993; ES-CoT, Mao et al. 2025, https://arxiv.org/abs/2509.14004 (abstract only) | −11 to −29 %, −16 %, up to −40 %; equal accuracy | side request with the thought so far closed, action head only; or `reasoning_control` |
| Exit at "Wait" when a trial answer is confident | DEER, Yang et al. 2025, https://arxiv.org/abs/2504.15895 | −19 to −80 % length, +0.3 to +5 points; code about −80 % | same, with `n_probs` on the action head |
| Entropy after a trial `</think>` | EAT, Wang et al. 2025, https://arxiv.org/abs/2509.26522 (abstract only); SyncThink, Li et al. 2026, https://arxiv.org/abs/2601.03649 (abstract only) | −12 to −22 %; −69 % tokens at equal accuracy | side request with `n_probs` |
| Slow first, then every "wait" becomes `</think>` | AlphaOne, Zhang et al. 2025, https://arxiv.org/abs/2505.24863 | LiveCodeBench +6 to +9 points; tokens −22 %, −14 %, +14 % | `reasoning_control`: after N tokens a paragraph that opens with a doubt word ends the thought |
| Ban doubt words | NoWait, Wang et al. 2025, https://arxiv.org/abs/2506.08343 | −13 to −31 % on 32B models; on 4B–14B and distilled models −9 to −17 points | `logit_bias` false; already tried softly; also hits the files written |
| Penalty on switching thoughts early | TIP, Wang et al. 2025, https://arxiv.org/abs/2501.18585 | α=3 for 600 tokens: AIME24 38.3 → 44.1 | not per position in llama.cpp |
| Sentence put into the thought's start | Thinking Intervention, Wu et al. 2025, https://arxiv.org/abs/2503.24370 | start is the best place; up to about −30 % length on MATH; beats the same words in the prompt | last assistant message with `reasoning_content` |
| Hint put into the thought again and again | ConciseHint, Tang et al. 2025, https://arxiv.org/abs/2506.18810 | Qwen3-4B GSM8K −49 % (prompt "be concise": −33 %), AIME −10 % | chunked requests with the thought prefilled back; costly |
| Empty thought prefilled | NoThinking, Ma et al. 2025, https://arxiv.org/abs/2504.09858 | better than thinking at equal small budgets; worse on code at pass@1 | `enable_thinking: false` or budget 0; in use |
| Draft steps of five words; sketches | Chain of Draft, Xu et al. 2025, https://arxiv.org/abs/2502.18600; Sketch-of-Thought, Aytes et al. 2025, https://arxiv.org/abs/2503.05179 (abstract only) | −80 to −92 % tokens with hand-made examples; without examples and under 3B it drops 10 to 27 points | as fields of the action with `maxLength`; examples in earlier turns |
| Free text before the constrained answer | Tam et al. 2024, https://arxiv.org/abs/2408.02442 (abstract only); CRANE, Banerjee et al. 2025, https://arxiv.org/abs/2502.09061 (abstract only) | strict formats lower reasoning; room to reason first gives up to +10 points | reason fields first in the schema |
| Warmer sampling | Pipis et al. 2025, https://arxiv.org/abs/2512.12895; Qwen3 model card, https://huggingface.co/Qwen/Qwen3-32B | loops fall with temperature; card: 0.6 for thinking, "DO NOT use greedy decoding" | `temperature` |
| Top-nσ | Tang et al. 2024, https://arxiv.org/abs/2411.07641 | n=1: GSM8K 82.0 % at T=1.5 (top-p 66.0, greedy 81.25); not always above greedy | `top_n_sigma: 1.0` (in the binary; not in the README's field list) |
| DRY | Weidmann et al. 2026, https://arxiv.org/abs/2608.22761 (abstract only) | loop rate about halved, MMLU and GSM8K kept; no reasoning or code models tested | `dry_multiplier` …; thought only, it also forbids copying code |
| Several short thoughts, take the first or vote | short-m@k, Hassid et al. 2025, https://arxiv.org/abs/2505.17813; Ghosal et al. 2025, https://arxiv.org/abs/2506.04210 | up to −40 % thinking tokens at equal or better accuracy; parallel +22 % over "think more" | one slot: cap, and draw again with a new seed |
| Think only when a short answer is unsure | CAR, Lu et al. 2025, https://arxiv.org/abs/2505.15154 (search result; it trains); Lewis-Lim et al. 2025, https://arxiv.org/abs/2510.21007 (abstract only) | CAR −21 to −45 % tokens; training-free signals beat chance, unevenly | two thought-free answers; think when they differ |
| Ask again with only the last answer | Think Twice, Tian et al. 2025, https://arxiv.org/abs/2503.19855 (abstract only) | AIME +1.8 to +2.3 points | a second turn; the harness has forms of it |
| Steer only at paragraph breaks | SEAL, Chen et al. 2025, https://arxiv.org/abs/2504.07986 | LiveCodeBench 44.5 → 51.7, tokens −13 %; word penalties get reworded; cutting at equal length is worse | no: llama.cpp steers every position |
| Take out an overthinking direction on the manifold | Huang et al. 2025, https://arxiv.org/abs/2505.22411 | −42 to −71 % tokens on math, −12 to −27 % on code; plain direction rebounds and collapses when strong | `--control-vector`, `--method pca` is the nearest; server-wide |
| Length-plan and progress directions | Sheng et al. 2025, https://arxiv.org/abs/2506.08390; Eisenstadt et al. 2025, https://arxiv.org/abs/2506.07240; Venhoff et al. 2025, https://arxiv.org/abs/2506.18167; Lin et al. 2025, https://arxiv.org/abs/2507.03704 (abstract only) | negative steering: fewer tokens, usually lower accuracy; progress vector about −30 %; −8.6 % tokens +1.3 % accuracy | as above; vector from short against long thoughts at `<think>` |
| Remove look-alike material | Lee et al. 2026, https://arxiv.org/abs/2601.07226; Kumar et al. 2025, https://arxiv.org/abs/2502.02542 (abstract only); Fan et al. 2025, https://arxiv.org/abs/2504.06514 (abstract only); against: Rodionov et al. 2026, https://arxiv.org/abs/2604.01161 (abstract only) | similar distractors: more tokens, less accuracy; decoys up to 17 times in coding agents | changed user text |

Needs training, so only named: Budget Guidance (a trained length predictor, https://arxiv.org/abs/2506.13752), learn-to-stop probes (Liu
& Wang; Zhang et al. https://arxiv.org/abs/2504.05419, −24 % tokens), Think-Anywhere, DeepTool, self-training for concise reasoning.
Surveys used to find the above: Zhu & Li 2025, https://arxiv.org/abs/2507.09662.

Not verified: DeepSeek's advice of temperature 0.5–0.7 for R1 (not opened); restarts for heavy-tailed run times (Luby et al. 1993,
Gomes & Selman, not opened); "a very small per-step budget is worse than none" (DeepTool, search snippet only, not in its abstract);
whether the budget sampler counts prefilled thought tokens; whether `reasoning_end` inserts the budget message.

## 3. Experiments

Common frame: 16 recorded prompts, same seed, 55 tokens/s. One arm with thoughts up to the limit is about 21,000 tokens, 6 to 7 minutes;
so two new arms against the recorded one fit into 15 minutes. Count in every experiment: tokens of thought (median), share at the
limit, and the share of useful next actions (changes a file that must change, or runs the check after a change), read one by one as before.
`END` is the id of `</think>`: `POST /tokenize {"content": "</think>", "with_pieces": true}` must give one token.

**A way to give the thought and the action different settings** (needed by 2, 6, 7): request one as now, streaming; at the first
`content` delta the thought is closed: abort. Request two: the same messages plus a last message
`{"role": "assistant", "reasoning_content": THOUGHT}` with `reasoning_budget_tokens: 0`, the action settings and the schema. Check once
that this gives the action and not more thought. If it does not: `POST /apply-template`, append the thought, the closing sentence
and `</think>` to the prompt string by hand, and `POST /completion` with `json_schema`.

### 1. Prefill the first words of the thought

- **Request:** add as last message `{"role": "assistant", "reasoning_content": OPENER}` (no `content`), everything else as recorded.
- **Values:** (a) `"The issue is"`; (b) control `"We need to"`; in a second run (c) a sentence the harness makes from the state: after a
  failed check `"The check printed X where Y was expected. The one change to make is"`, before a first write `"Next I write PATH. It must"`.
- **Expected:** (a) and (c) shorter than recorded, (b) as long or longer. Why: the length is planned at the start (Sheng), a sentence at
  the start of the thought is followed where the same words in the prompt are not (Wu, Yang), and the owner's opener count (78 % against 16 %).
- **Risk:** the opener may be a sign of the state and not a cause; then (a) equals (b) and the matter is settled in 12 minutes. "The issue"
  on a turn where nothing is wrong invents one. Check that the deltas arrive as `reasoning_content` and that the budget still closes.

### 2. A warmer thought

- **Request:** `temperature: 0.7` (recorded: 0.2 on first attempts); second arm `temperature: 1.0, top_n_sigma: 1.0`.
- **Prompts:** 16 turns at base heat whose thought ran to the limit, at least half of the repeating kind.
- **Also count:** repeated 8-grams in the thought.
- **Expected:** fewer runs to the limit of the repeating kind (22 % of them); the other kinds little changed. Why: Pipis et al., the Qwen card.
- **Risk:** the action is drawn warmer too. If actions get worse, use the split above: thought at 0.7, action at 0.2. Only in that split try
  `dry_multiplier: 0.8, dry_base: 1.75, dry_allowed_length: 8, dry_penalty_last_n: 1024` on the thought: in one request DRY would punish
  the action for copying the code that the thought drafted.

### 3. Take material out of the prompt

- **Request:** changed user text only. (a) without the other steps of the plan (the current step and one line that the earlier ones are
  done); (b) also without the content of files that the step does not name (names and sizes stay, the tool to read them stays).
- **Also count:** thoughts that speak of another step or another file; turns that then only look.
- **Expected:** shorter, most in the 26 % that talk about other steps. Why: Lee et al. (look-alike material lengthens reasoning, input
  length does not), Kumar et al., Fan et al. It would also explain why short earlier thoughts help in single files and little in projects.
- **Risk:** Rodionov et al. found the opposite for material that does not look like work. The model may need one more look; count it.

### 4. Is the action settled early? (a measurement, 2 minutes)

- **Request:** no thought is generated. For each recorded thought cut at 0, 125, 250, 500 tokens and whole: prompt + cut thought + the
  closing sentence + `</think>` (the split's second request), schema reduced to tool and path or `max_tokens: 40`, `temperature: 0`.
- **Count:** the first cut at which tool and path equal those after the whole thought; the share settled by 250.
- **Expected:** most are settled by 250 to 500. Why: Liu & Wang, DEER, ThinkBrake's oracle, Lorup ("delivered late").
- **Use:** it says what budget to set instead of 1,000, and whether 5 and 6 can gain anything.
- **Risk:** settled is not right: a thought that ends in one more look is "settled" on looking. Judge the settled action as well.

### 5. A bonus on the end of thinking

- **Request:** `logit_bias: [[END, b]]` with b = τ·T; arms τ = 1 and τ = 3 (at T 0.2: 0.2 and 0.6; at T 0.7: 0.7 and 2.1).
- **Also count:** thoughts under 30 tokens.
- **Expected:** thoughts that were about to end by themselves end sooner (−10 to −30 %); runs to the limit hardly change. Why: ThinkBrake
  is this bonus at sentence ends; Lorup's null result and Sheng's "unstable" say the stop token is not what keeps a long thought going.
- **Risk:** an end in the middle of a sentence; too early on hard turns (Liu & Wang from α 0.6). A bonus that grows with length is not
  published (one search); it needs the thought cut into pieces and prefilled back, so only after this arm shows a gain.

### 6. End the thought on a sign

- **Before any model:** run three detectors over the saved thoughts that ran to the limit and note the token at which each fires:
  a code line (a fence, or three lines that look like code), a repeated 8-gram, a paragraph after token 300 that opens with
  "Wait", "Alternatively", "Hmm", "But wait". That is the saving this can reach at most.
- **Request:** `reasoning_control: true`, streaming; when a detector fires, `POST /v1/chat/completions/control {"id": ID, "action": "reasoning_end"}`.
- **Arms:** code sign only; all three.
- **Also count:** does the action write what the thought was drafting.
- **Expected:** the 38 % that draft code and the 22 % that repeat end hundreds of tokens sooner, and more of them write. Why: AlphaOne
  (after a point each "wait" becomes the end: +6 to +9 points on LiveCodeBench), DEER, Circular Reasoning, Lorup.
- **Risk:** the answer may still be a look (only writing allowed gave 5 of 12). It is unknown whether `reasoning_end` inserts the closing
  sentence. Try a closing sentence per sign through `reasoning_budget_message`, for the code sign: "I have the code; I write it into the file now."

### 7. The thought as fields of the action

- **Request:** `chat_template_kwargs: {"enable_thinking": false}`, `reasoning_budget_tokens: 0`, and three required string properties
  in front of the action's own: `seen`, `cause`, `change`, each `maxLength: 160`.
- **Prompts:** 8 turns where work went on, 8 stuck ones. Arms: fields; fields with two earlier turns shown in that form.
- **Expected:** about 100 tokens before every action, by grammar. On stuck turns better than no thought, worse than a good long one.
  Why: Chain of Draft (works with examples, drops without), Tam and CRANE (room to reason before the constrained part).
- **Risk:** `maxLength` cuts in the middle of a sentence; the fields may fill with stock phrases. It is a middle rung for the ladder
  "no thought, then fields, then a full thought", not a replacement of thinking.

### 8. A short thought or a new draw

- **Request:** as recorded, but the client aborts the stream when the thought reaches 400 tokens without having closed, and asks again
  with the next seed (`temperature` at least 0.7); three seeds for each prompt. The server's budget is not used for this, because it
  would close the thought instead of dropping it.
- **Count:** for each prompt, how many of 3 draws close by themselves under 400, and whether those actions are more useful than forced ones.
- **Expected:** if draws of one prompt differ, redrawing pays (Hassid: the shortest chain is the most often right; s1: short ones
  started on the right track). If a prompt is always short or always long (Sheng: planned from the question), redrawing is waste and
  the prompt is the thing to change. Either answer is worth the 6 minutes.
- **Risk:** each redraw costs 7 seconds; at temperature 0.2 the draws hardly differ.

### 9. Two thought-free answers as the switch

- **Request:** twice without thinking, seeds 1 and 2, `temperature: 0.8`, tool and path only, `max_tokens: 40`. Equal: act without a thought.
  Different: think.
- **Count:** how often they agree on turns where work went on and on stuck turns; whether the agreed action equals the recorded one after thinking.
- **Expected:** agreement where thinking added nothing. It would sharpen "think only after a turn without progress" by one turn.
  Why: Lewis-Lim et al., CAR, Ghosal.
- **Risk:** two answers can agree and be wrong. It chooses effort; it proves nothing.

### 10. A direction for length, not for doubt (hours, not minutes)

- Pairs: the prompt up to `<think>` of turns whose thought stayed short against those that ran to the limit (Sheng), or early against
  late words of one thought (Eisenstadt); `--method pca` (Huang: the plain mean difference carries noise that makes the effect rebound).
- It stays server-wide, so it bends the action too. Park it until 1 to 6 are known.

## 4. What the papers say not to spend more runs on

- **More doubt words banned, or banned harder.** On small and distilled models NoWait loses 9 to 17 points, and SEAL found that the
  model rewords the doubt. That is the owner's result too (95 instead of 154 doubt words, thoughts as long).
- **Telling the budget or asking for brevity.** s1: control 40 to 60 %, and the model trades shorter steps for more steps; the owner's
  runs say the same. (On easy sums "be concise" did cut a 4B model by a third in ConciseHint's table; no such figure for hard tasks.)
- **A message at the start of the thought that names the budget.** PR #25961's tester: mixed to negative.
- **A lower hard limit alone.** SEAL: cutting at equal length is worse than steering (85.0 against 89.4); Koh et al.
  (https://arxiv.org/abs/2609.03633, abstract only): after a forced end the reasoning often goes on in the answer.

## 5. llama.cpp pages opened

- Server README: https://raw.githubusercontent.com/ggml-org/llama.cpp/master/tools/server/README.md
- Grammar README: https://raw.githubusercontent.com/ggml-org/llama.cpp/master/grammars/README.md
- Budget sampler: https://github.com/ggml-org/llama.cpp/pull/20297 ; soft warning (draft): https://github.com/ggml-org/llama.cpp/pull/25961
- Prefill on reasoning models: https://github.com/ggml-org/llama.cpp/pull/22727
- Loops, second paper: https://arxiv.org/abs/2601.05693 ; agents: https://arxiv.org/abs/2502.08235 ; injected thoughts: https://arxiv.org/abs/2506.10979
