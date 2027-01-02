# Controls over the thinking phase in this llama.cpp server

Source read: `/Users/kakkoidev/Code/llama.cpp-dflash2/src` at commit `56354d96` (6 Dec 2026). Nothing was built, run or contacted.
All statements are "by the code as read". Paths are relative to that folder. `S` = `tools/server`, `C` = `common`.

## Facts about this set-up that decide most answers

- **Flint's chat template** (read from the GGUF metadata, `tokenizer.chat_template`, 2328 bytes): the generation prompt is only
  `<|assistant|>`. The template does **not** open `<think>` itself and has **no** `enable_thinking` or `reasoning_effort` variable.
  An assistant message is rendered as `<|assistant|>` + `<think>{{reasoning_content}}</think>` (if any) + content.
  `<think>`/`</think>` are stripped from system, user and tool texts, not from assistant texts.
- The template matches none of the special parsers (`C/chat.cpp:1448-1616`), so the differential autoparser is used
  (`C/chat.cpp:1780-1813`). By inference (not run): reasoning start `<think>`, end `</think>`, mode TAG_BASED.
- **Flint is a sliding-window-attention model** (`src/models/flint.cpp:13-16,102`). That changes what prompt reuse costs (question 6).
- The start script `host-flint-stream.sh` has `--reasoning-budget ${BUDGET:-4000}` (not 2000 unless `BUDGET=2000` is set) and
  `--reasoning-budget-message $'\n\nI have thought enough; time to act.\n'`, `--top-p 0.95 --top-k 20`, `--cache-ram 0`, `-np 1`.
- The harness (`internal/llm/chat.go:40-74`) sends `temperature`, `seed`, `max_tokens`, `reasoning_budget_tokens` (= chars/5),
  `reasoning_budget_message` only when thinking is on, `chat_template_kwargs.enable_thinking=false` + `reasoning_effort:"none"` when
  quiet, `response_format`, and any key of `c.Extra`. Messages carry `reasoning_content` (`message.go:18`).

## 1. Reasoning budget

- **A sampler, not a prompt edit.** `C/reasoning-budget.cpp`: state machine IDLE → COUNTING → (WAITING_UTF8) → FORCING → DONE.
  It is applied before every other sampler (`C/sampling.cpp:652`).
- **Counting** starts when the start tag token sequence is accepted (`<think>` = 150006) and every accepted token after it takes one
  off (`reasoning-budget.cpp:84-86,121-123`). The end tag is looked for first, so `</think>` is not counted (`:100-106`).
  Tokens of the generation prompt are fed in too (`C/sampling.cpp:331-334`), so a prefilled thought counts against the budget.
- **At the limit**: the forced sequence = tokens of `reasoning_budget_message` (tokenised with special tokens parsed) + the first end
  tag (`S/server-schema.cpp:387-400`). One forced token per step: every other logit is set to −inf (`reasoning-budget.cpp:171-191`).
  The message is therefore generated text: it is in the context, in `reasoning_content`, and in `completion_tokens`. It is not counted
  in the budget. A multi-byte character is allowed to finish first (`:124-133`).
- **Per request**: `reasoning_budget_tokens` (alias `thinking_budget_tokens`) replaces the server's value, lower or higher, no clamp;
  `-1` or absent = the server's `--reasoning-budget` (`S/server-common.cpp:1770-1774`; limits −1..INT32_MAX, `server-schema.cpp:355-357`).
  So a request cannot ask for "no limit" when the server has one; send a very large number. `0` = forced end right after `<think>`.
  `reasoning_budget_message` replaces the server's message; `""` gives the bare `</think>` (`server-common.cpp:1780`).
- **Soft form: not found in this source.** `apply` does nothing unless the state is FORCING (`reasoning-budget.cpp:174-177`).
- A new `<think>` after the end re-arms a full budget (`:151-166`).
- **Manual end**: `common_reasoning_budget_force` (`:296-315`) moves COUNTING → FORCING at once; see question 6.

## 2. logit_bias during thinking

- `logit_bias` is the first sampler of the chain (`C/sampling.cpp:337-350`), built once per request; it adds the bias to the logit
  (`src/llama-sampler.cpp:3898-3910`) at every step, thought and answer alike. No phase awareness.
- Special tokens are accepted **by id**: `[[150007, 3.0]]` or `{"150007": 3.0}`; `false` bans (`S/server-schema.cpp:402-441`).
  A string key is tokenised **without** special parsing (`:423,436`; default `parse_special=false`, `C/common.h:1218-1222`), so
  `"</think>"` as a string would bias the pieces of the plain text, not token 150007.
- **Order at each step** (`C/sampling.cpp:614-696`): budget sampler → chain [logit_bias → penalties → dry → top_n_sigma → top_k →
  typical_p → top_p → min_p → xtc → temperature → dist] (`:356-415`, order from `C/common.h:268-278`) → the chosen token is checked
  against the grammar; if refused, resample with budget → grammar → chain (`:666-693`). With `mirostat` 1/2 the chain is only
  logit_bias → temperature → mirostat (`:416-424`).
- **As a soft limit**: a positive bias on 150007 works mechanically, but it is a constant pull, not one that grows towards the limit;
  it can end the thought after one word. While the budget sampler forces, the bias has no effect.
- **`</think>` in the answer**: the bias stays on during the answer. With `response_format` the grammar refuses `</think>` everywhere
  except inside a JSON string, because the generated grammar knows the tag as characters, not as a token
  (`C/chat-auto-parser-generator.cpp:162` uses `p.until(string)`). Inside a string it would come out as the 8 characters `</think>`
  in `content`. Without a grammar it is plain text in `content` (parser: optional thought, then `content(rest)`, `:181`). The budget
  sampler ignores a second `</think>` (DONE only listens for `<think>`).
- Useful the other way round: `[[150006, false]]` bans `<think>`. For Flint this is the only true "no thinking" (see 4 and 8).

## 3. Grammar / JSON schema and thinking

- With `response_format` the grammar is **not lazy** (`chat-auto-parser-generator.cpp:84-93`: lazy only for tools with
  `tool_choice` auto). It is applied from the first token, but it is built from the whole parser
  `<|assistant|>` + optional(`<think>` anything-until-`</think>` `</think>`) + JSON (`:133-138,158-163`). So the thought is inside the
  grammar and unconstrained. The generation prompt is fed to the grammar first (`C/sampling.cpp:306-320`).
- A lazy grammar (tools) is held off while the budget sampler counts or forces (`C/sampling.cpp:469-482`), and the end tag is
  replayed into it afterwards (`:494-506`).
- **A request's own `grammar`** (GBNF): allowed on `/v1/chat/completions`, but not together with `json_schema`/`response_format`
  schema ("Cannot use both", `S/server-common.cpp:1602-1606`) nor with tools (`:1710-1713`). It becomes a USER grammar
  (`S/server-schema.cpp:292-301`), never lazy (`grammar_lazy`/`grammar_triggers` of a chat request are dropped,
  `server-common.cpp:1807-1809`), and it is **not** advanced over the generation prompt (`C/common.h:223-228`, `C/sampling.cpp:309`).
  So it constrains everything from the first generated token, the thought included, and must spell out `<think>` … `</think>` itself.
- GBNF can name tokens: `<[150006]>`, `<[150007]>`, `!<[150007]>`; a token named this way is excluded from character rules
  (`src/llama-grammar.cpp:198-235,645-654`; `grammars/README.md:70-82`). Repetition `{m,n}` is limited to about 2000 expanded rules
  (`llama-grammar.cpp:15,566`).
- **The reasoning parser is unchanged** by a user grammar: as long as the output is `<think>…</think>answer`, it is split into
  `reasoning_content` and `content` as before.
- **Danger**: at the budget the forced tokens must be legal in the grammar. If the grammar refuses them, every candidate is −inf on
  the resample (`C/sampling.cpp:681-693`); the assert at `:691` may end the server process. A thought grammar must either bound its
  own length (and the budget be set out of reach) or admit the forced message at any point.
- A third way that needs no GBNF: put the outline **into the JSON answer**. `maxLength`, `minLength`, `pattern` are supported
  (`C/json-schema.cpp:209-220`) and required properties are emitted in the order of `properties` (`C/json.h:24`,
  `C/json-schema.cpp:162-164`, `C/json-schema-to-grammar.cpp:739-753`).
- `reasoning_format:"none"` + `response_format`: the reasoning parser becomes empty (`chat-auto-parser-generator.cpp:118-120,154-156`),
  so the grammar is JSON only and the model cannot open a thought at all.

## 4. Prefilling the thought

- **A trailing assistant message is a prefill** when the server runs with the default `--prefill-assistant`
  (`C/common.h:689`; `S/server-common.cpp:1688-1695`). Two assistant messages at the end are refused (`:1690-1692`).
- `continue_final_message`: `true` (auto), `"reasoning_content"`, `"content"` (`C/chat.cpp:749-766`). When it is given explicitly,
  `"add_generation_prompt": false` must be given too, else "Cannot set both…" (`server-common.cpp:1684,1696-1698`).
  Auto: content empty and `reasoning_content` not empty → continue the thought; otherwise continue the content (`C/chat.cpp:1712-1720`).
- **What is rendered** (`chat-auto-parser-generator.cpp:45-62`): the messages without the last one, then
  `<|assistant|>` + `<think>` + its `reasoning_content`, and for the content mode also `</think>` + its content. So:
  - `{"role":"assistant","content":"","reasoning_content":"The check fails because"}` → the model goes on inside the thought.
  - the same with `"continue_final_message":"content","add_generation_prompt":false` → the thought is closed and the answer starts.
  - content mode **without** `reasoning_content` still renders an empty `<think></think>` before the content (`:49-55`).
- The prefilled words are not sent back in the stream (`C/chat.cpp:2129-2132`) unless `"echo": true`. They count against the budget.
  The grammar of a JSON schema is advanced over them (`C/sampling.cpp:309-320`).
- Named options: `reasoning_format` per request (`none`/`auto`/`deepseek`/`deepseek-legacy`, `server-common.cpp:1705-1708`);
  `chat_template_kwargs` per request, merged over the server's (`:1721-1725`); `enable_thinking` only as a key of
  `chat_template_kwargs` (`:1727-1735`) or via `reasoning_effort:"none"|"off"` (`:1738-1748`) — it only sets a template variable,
  which **Flint's template does not read**; `add_generation_prompt` per request (`:1684`); `echo` (`:1762`);
  `reasoning_control` (`:1781`). `thinking_forced_open` and a field named `prefill`: **not found in this source**.
- `POST /apply-template` with the same body returns the rendered prompt without generating (`S/server-context.cpp:6403-6416`):
  the cheap way to see what a prefill really renders to.

## 5. Samplers

- Every field is per request (`S/server-schema.cpp:91-194,245-269,473-482`); defaults are the server's start-up values
  (`:495`), which are the built-in ones (`C/common.h:232-278`) unless a flag or the model's metadata says otherwise:
  `temperature` 0.8, `top_k` 40 (script: 20), `top_p` 0.95, `min_p` 0.05, `top_n_sigma` −1 (off), `typical_p` 1.0 (off),
  `xtc_probability` 0 (off), `xtc_threshold` 0.1, `dynatemp_range` 0, `dynatemp_exponent` 1, `repeat_penalty` 1.0 (off),
  `repeat_last_n` 64, `presence_penalty` 0, `frequency_penalty` 0, `dry_multiplier` 0 (off), `dry_base` 1.75,
  `dry_allowed_length` 2, `dry_penalty_last_n` 64 (0 = off; no "−1 = whole context" here, `src/llama-sampler.cpp:3621`),
  `dry_sequence_breakers` `["\n", ":", "\"", "*"]`, `mirostat` 0, `mirostat_tau` 5, `mirostat_eta` 0.1, `adaptive_target` −1,
  `adaptive_decay` 0.9, `min_keep` 0, `seed`, `samplers` (array of names or a string of letters).
- **They apply equally to thought and answer**: one chain per request, built at the start (`S/server-context.cpp:2055`). Only the
  budget sampler and a lazy grammar know which phase it is.
- The chain's history is the whole prompt plus what was generated (`server-context.cpp:489-511`), so penalties and DRY also punish
  repeating the tail of the prompt, and they act on the JSON answer (file contents that must be copied) as much as on the thought.
- **Different sampling for thought and answer in one request: not found in this source.** Two requests do it (see the list below).

## 6. Stopping and streaming

- **`stop` sees the thought.** The check runs on all generated text before it is split (`S/server-context.cpp:2134-2162`,
  `:715-748`); `<think>`/`</think>` are in that text because they are preserved tokens (`:4789-4792`,
  `C/chat-diff-analyzer.cpp:324-325`). A stop inside the thought ends the whole request; the cut thought comes back as
  `reasoning_content` with empty `content`, without a parse error (lenient parse, `C/chat.cpp:2021`, `C/peg-parser.cpp:864-866`).
  `"stop": ["</think>"]` ends a request exactly when the thought ends.
- **Closing the stream**: the stream callback checks the socket before each chunk and every second while waiting
  (`server-context.cpp:48,5479-5526`); the reader's destructor posts a cancel to the front of the queue
  (`S/server-queue.cpp:620-635`) and the slot is released (`server-context.cpp:3080-3089`). So within one token or one second.
  Exception: a request with the header `X-Conversation-Id` keeps generating (`S/server-stream.cpp:580-598`); the harness sends none.
- **Release keeps the slot's tokens and KV** (`server-context.cpp:686-712`), generated ones included. `cache_prompt` is on by
  default (`C/common.h:660`) and the next request reuses the common token prefix (`server-context.cpp:4101-4103`).
  `--cache-ram 0` only switches off the store for idle slots, not this. `n_keep` matters only for context shift.
- **Flint and sliding window**: the prefix can be reused directly only if at most one token was generated beyond the point where
  the new prompt goes its own way (`S/server-slot-sched.cpp:13-27`). Otherwise the server restores the checkpoint it made 4 tokens
  before the end of the prompt (`server-context.cpp:4485-4500,4564-4566`; on because `n_swa > 0`, `:4376-4379`) and re-evaluates
  from there: the kept thought is read again, the prompt is not. `--swa-full` at start-up would remove that cost, for more memory.
- **The cheapest way is not to leave the request**: send `"reasoning_control": true`, read the `id` of the stream
  (`chatcmpl-…`), and `POST /v1/chat/completions/control {"id": "...", "action": "reasoning_end"}` (`S/server.cpp:198`,
  `server-context.cpp:6039-6074,3090-3115`, `S/README.md:1477,1595-1609`). The budget sampler starts forcing at once: the request's
  `reasoning_budget_message` + `</think>`, then the answer follows in the same stream. Nothing is re-read. Limits: it only acts
  while the thought is open; `success: true` is returned even when it did nothing (`:3114-3115` ignores the result); the words
  injected are those of the original request, the control call carries none.

## 7. Control vectors

- `--control-vector`, `--control-vector-scaled`, `--control-vector-layer-range` are applied once when the context is made
  (`C/arg.cpp:2988-3015`, `C/common.cpp:1465-1480`). `tools/server` never mentions them: **start-up only**.
- Per-request activation steering: **not found in this source**. The nearest thing is the per-request `lora` field
  (`S/server-schema.cpp:232-240`: id and scale of adapters loaded at start-up); a change of scale clears the slot's cache
  unless it is an aLoRA (`S/server-context.cpp:1948-1954`).

## 8. Other things that bear on thought length and repetition

- **A quiet request still gets the server's budget message.** The harness sends no `reasoning_budget_message` when thinking is off,
  so the server's own is used (`S/server-common.cpp:1780`): Flint writes `<think>`, and then the tokens of
  "I have thought enough; time to act." and `</think>` are forced, one decode step each. `"reasoning_budget_message": ""` leaves
  only `<think></think>`; `"logit_bias": [[150006, false]]` leaves nothing.
- **`enable_thinking:false` and `reasoning_effort:"none"` do nothing for Flint** (template has no such variable); what makes a quiet
  request quiet today is only `reasoning_budget_tokens: 0`.
- **A prefilled thought longer than the budget switches the budget off**: forcing starts inside the prefill, runs out of forced
  tokens on the prefill's own tokens and ends in DONE without `</think>` (`reasoning-budget.cpp:138-149`). Keep prefills short.
- **A `<think>` token inside the answer re-arms the budget** (`:151-166`) and would later force the message into the answer.
- `max_tokens` counts thought and answer together (`S/server-schema.cpp:46-50`). `t_max_predict_ms` ends the whole request at the
  next newline after that time (`server-context.cpp:2243-2248`), not just the thought.
- `n_probs`/`logprobs` streams the top probabilities per token, also in the thought (`server-schema.cpp:182-194`).
- `max_tokens: 0` evaluates the prompt into the cache and generates nothing (`server-schema.cpp:50`).
- Model metadata can set sampling defaults (`C/common.cpp:1118-1136`); not checked for Flint's file.

## Request fields that can be set today

**Soft limit on thinking** — *works by the code, but it is a constant pull, not a growing one; no built-in soft limit exists.*
```json
{"logit_bias": [[150007, 2.0]], "reasoning_budget_tokens": 400}
```
Growing pull only by stages: each stage `max_tokens` small and the thought so far as trailing `reasoning_content`, bias higher each
time. *Works only if* the re-sent thought tokenises as it was generated; otherwise each stage re-reads the thought.

**Prefilled first sentence of the thought** — *works by the code* (no trailing space; the words are not echoed in the stream).
```json
{"messages": [..., {"role": "assistant", "content": "", "reasoning_content": "The check fails because"}],
 "logit_bias": [[150006, false]]}
```
The ban on `<think>` is optional: it stops a second thought from being opened.

**Thought constrained to an outline** — three forms:
```json
{"response_format": {"type": "json_schema", "json_schema": {"name": "action", "strict": true, "schema": {"type": "object",
  "properties": {"cause": {"type": "string", "maxLength": 160}, "fix": {"type": "string", "maxLength": 160}, "...": {}},
  "required": ["cause", "fix", "..."]}}},
 "reasoning_budget_tokens": 0, "reasoning_budget_message": "", "logit_bias": [[150006, false]]}
```
*Works by the code*: the outline is the first fields of the answer, real thinking is off.
```json
{"grammar": "root ::= <[150006]> \"\\n\"? \"Cause: \" line \"Fix: \" line <[150007]> answer\nline ::= [^\\n]{1,160} \"\\n\"\nanswer ::= ...",
 "reasoning_budget_tokens": 100000}
```
*Works only if* `response_format` is left out and the JSON of the answer is written as GBNF by hand, and the budget cannot fire
inside the outline (else the server may stop).
Outline as prefill (`"reasoning_content": "Cause:"`) — *works by the code*, but only the first heading is fixed.

**Anti-repetition sampling during the thought** — *works by the code for the whole request; for the thought alone only with two
requests.*
```json
{"dry_multiplier": 0.8, "dry_base": 1.75, "dry_allowed_length": 2, "dry_penalty_last_n": 256,
 "repeat_penalty": 1.05, "repeat_last_n": 128}
```
Thought alone: request 1 with these fields and `"stop": ["</think>"]`; request 2 with the same messages plus
`{"role":"assistant","content":"","reasoning_content":"<the thought>"}`, `"continue_final_message":"content"`,
`"add_generation_prompt":false`, plain sampling and `response_format`. The prompt is not read again; the thought is, unless it
tokenises exactly as generated.

**Ending a thought early from the client** — *works by the code.*
```json
{"reasoning_control": true, "reasoning_budget_message": "\n\nI have thought enough; time to act.\n"}
```
then, while reading the stream, `POST /v1/chat/completions/control` with `{"id": "<id of the chunks>", "action": "reasoning_end"}`.
Without it: close the stream (slot free within a token or a second) and send request 2 as above with the part of the thought to
keep.

**Not possible without changing the server**: a bias that grows towards the budget; different samplers for thought and answer in
one request; a grammar for the thought together with `response_format`; new words at the moment of `reasoning_end`; control
vectors or any activation steering per request.
