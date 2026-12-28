# Blood: what it can do, and what it means for untildone

A report on the Blood programming language ([anomalyco/blood](https://github.com/anomalyco/blood)), version 0.0.25, read and tried on
28 December 2026. Each claim is marked: **tried** means we ran it on our machine (Linux x86-64, 4 cores, no graphics card, Clang 18);
**docs** means it is what the project's own documents say and we did not run it.

Not to be confused with `jkindrix/blood`, another language of the same name.


> **The language itself** (what the repository holds, every feature with an example that was run, the toolchain, platforms,
> UI, what is weak, and what a harness like this one would find or miss in Blood) is in
> [BLOOD-LANGUAGE.md](BLOOD-LANGUAGE.md). This file is about what a small model does with Blood in this harness.

## In short

- Blood is a general-purpose language that compiles to native code and WebAssembly. One toolchain (`blood`) checks, tests, builds,
  runs, lints, profiles and manages packages. Its libraries are in the same repository as the compiler.
- It is **early pre-alpha**. Its README says: it will change a lot, no backward compatibility before 1.0, the ownership checker has
  known gaps, the cryptography and TLS are unaudited and not for production.
- It covers the whole stack on paper: command-line tools, terminal UIs, native windows, web (WebAssembly), HTTP servers and clients,
  SQL databases, data formats. So one language could do everything untildone and its users build.
- A small model does not know it. Without help, a 4B model wrote pseudo-code. Blood answers that with a guide made for agents
  (`blood guide`) and compiler errors that carry a hint. The branch `blood` of untildone puts both to work, and makes the model
  write Blood only. Measured: 0 of 31 Blood runs really right, against 5 of 12 in Python with the same model; one Blood program
  was right for every right input.

## What we tried ourselves

| What | Result |
|---|---|
| Install with the project's installer, version 0.0.25, into a folder of our own | worked; needs glibc 2.27+, Clang 16+, a Haswell or newer CPU |
| A program in one file: `blood run FILE.blood -- ARGS`, standard input, stderr, exit codes | worked; first compile about 1.2 s, later runs 8 ms |
| A package: `blood new`, `blood check`, `blood test`, `blood run`, `blood build` | worked; test 0.9 s, build 0.65 s |
| Size of a built "hello" | 107 KB, linked to libc only |
| Six small programs of our bench, written by us in Blood (table aligner, CSV to JSON, log statistics, Markdown to HTML, Roman numerals with tests, duplicate finder) | all pass their hidden checks; 30 to 60 lines each |
| A terminal UI: the counter from the `tui` README, on Linux | built in 10 s to a 944 KB program; drew its screen in a pseudo-terminal and quit cleanly on `q`. We did not confirm that a key press changed the count |
| Build for WebAssembly (`--target wasm32-wasi`) from Linux | worked: 5 KB module |
| Build for Linux arm64 and for musl from Linux x86-64 | failed here: a sysroot is missing (the message says what to install) |
| Build for macOS and Windows from Linux | failed at the linker; those need their own host or SDK |
| Native windows (`ui`) | not tried: no display and no graphics card here |
| A wrong program | the compiler names the place and gives a hint, for example: ``unbound_name: int ... hint: `int` is `i64` (or `u64` for a count)`` |

## Platforms (docs: `docs/targets.md`)

| Target | Outputs | State according to the project |
|---|---|---|
| macOS arm64 | program, C library, static library, hot-reload image | tested in CI (macOS 15+), release binary |
| Linux x86-64 (glibc) | the same | tested in CI (Ubuntu 24.04), release binary |
| Linux arm64 (glibc) | the same | release CI, cross-built and smoke-tested in an emulator |
| Linux musl, x86-64 and arm64 | program, static library | cross-compile; needs musl |
| Windows x86-64 | program, C library | **experimental**, tested in CI |
| Windows arm64 | program, C library | experimental, cross-compile only |
| macOS x86-64 | program, C library | cross-compile only, no CI |
| WebAssembly (`wasm32-unknown`, `wasm32-wasi`) | program, C library | tested in CI for the UI preview; needs `wasm-ld` |
| iOS, Mac Catalyst, tvOS, visionOS, watchOS | static library only | cross-compile on a Mac with Xcode |
| Android arm64 | program, C library | cross-compile with the Android NDK (API 28+) |

For untildone's users this means: Mac (Apple silicon) and Linux are the solid ones. Windows is marked experimental. Intel Macs have no CI.

## Command-line programs

- **docs:** the `cli` library derives a parser from a type, like clap in Rust: a struct is a command, its fields are options, flags
  or positional arguments; an enum is a set of subcommands. Help, usage, error messages and shell completion come from the same
  description.
- **tried:** arguments (`std.os.args()`), standard input and output, stderr (`std.sys.Stdio.eprintln`), exit codes (`main() -> u8`),
  reading files and folders, failures that the compiler makes you handle (`fails { ... }`, `?`, `try ... catch`).
- **docs:** processes (`std.sys.Process`), pseudo-terminals (`pty`), walking folders with `.gitignore` (`walk`), watching folders
  (`watch`), reading a Git repository (`git`).
- **docs:** 24 tools ship as examples of what it can do: awk, sed, grep, jq, fd, fzf, diff, bat, wc, sort, du, a CSV tool, a TOML
  tool, a Markdown renderer, a process viewer, a SQLite runner, a terminal emulator and others.

## Terminal UI (`tui`)

- **docs:** full-screen and inline terminal apps on macOS and Linux. You write a `draw` function and an `update` function (the same
  shape as Bubble Tea or Elm).
- **docs:** layout in whole cells (rows, columns, boxes, borders, padding, scrolling, overlays), mouse hit testing, focus with traps
  for dialogs, themes, text input, a virtual list for long lists, key chords, a command palette with fuzzy search.
- **docs:** ready widgets in `tui.kit`: panel, card, status bar, key hints, tabs, modal, confirm dialog, toast, spinner, table with
  sorting.
- **docs:** a headless test driver (`TestApp`) with audits of layout, frames and focus, so a UI can be tested without a terminal.
- **tried:** it builds and draws on Linux (see the table above). Windows terminals are not named in its README.

## Native windows (`ui`)

- **docs:** windows drawn on the GPU, with layout, text, controls, keyboard, animation, and screen reader support.
- **docs:** macOS is the main platform. Linux needs Clang 19+, a Vulkan driver, `wgpu-native` and the development packages for
  Wayland, XCB, xkbcommon, FreeType, HarfBuzz and Fontconfig; on Linux there is no screen reader support, no input method under
  Wayland and no horizontal scrolling. Windows is experimental (Win32, Direct3D 12, DirectWrite).
- **docs:** file dialogs, notifications, clipboard and stored credentials (`ui.desktop`) are complete on macOS, partial on Windows,
  and return `Unsupported` on Linux.
- **docs:** the same UI code has hosts for the browser (`ui.web`), Android (`ui.android`) and iOS (`ui.ios`).
- **docs:** a UI can be tested headless, also on Linux without the graphics packages.

## Everything else it has (docs: `pkg/README.md`; "early" = least tested)

| Area | Libraries |
|---|---|
| Data formats | JSON (in `std`), CSV, TOML, YAML (early), XML, Markdown to HTML or terminal, PDF (read, split, merge), Protobuf with code generation, MessagePack (early), CBOR (early), Arrow (early), Parquet read (early), HTML escaping (early), Mermaid diagrams to SVG, GGUF model files (early), semantic versions (early), settings from `.env` and TOML |
| Compression | gzip, deflate, zstd (in `std`), brotli, lz4 (early), snappy (early), xz (early), tar, zip |
| Databases | SQLite files read and written in pure Blood (`bsqlite`), PostgreSQL client, Redis client (early), an embedded key-value store, one SQL interface over SQLite and PostgreSQL |
| Networking | HTTP/1.1 and HTTP/2 clients and servers with routing, OpenAPI, server-sent events and WebSockets; HTTP/3 (early); gRPC; JSON-RPC (early); an MCP server (early); TLS 1.3 (unaudited); QUIC (early); JWT (early) |
| Text | regular expressions, diff and patch and three-way merge, fuzzy matching, a syntax highlighter for ten languages, Tree-sitter grammars, terminal control sequences, **`grammar`: holds model output to a JSON Schema, a regular expression or an EBNF grammar** |
| Numbers and collections | decimal for money (early), rationals (early), big unsigned integers (early), vectors and matrices, BLAS (early), graphs (early), k-means, caches (early), rate limits (early), retry and cron schedules, bitmaps, sketches, tries |
| Cryptography | all marked early and unaudited: do not use in production |
| Graphics, audio, time | image decode, resize, encode; SVG; colors; shaders that also run on the CPU; sound synthesis; FLAC (early); lossless video frames (early); time zones; animation curves |
| Systems | C headers from Blood structs, object file formats, Objective-C and Java interop, a sandboxed Lua interpreter (early), logs, Prometheus metrics (early), OpenTelemetry (early), property tests and model checking (`verify`) |

## The language and its tools (docs, partly tried)

- Ownership without a garbage collector: parameters borrow; `mut` and `move` are written at the call. `let` is mutable.
- Failures are part of a function's type (`fails { E }`) and must be handled or passed on with `?`.
- **Services** (effects): a function lists what it uses (`needs { std.sys.Fs }`), and a test can replace it: an in-memory file
  system, a simulated clock, simulated tasks. This is what would make a supervisor testable without real processes and waiting.
- Tests in the language (`test "name" { ... }`), property tests that shrink a failing input, model checking, replay of a failing seed,
  fuzzing, sanitizers.
- Incremental checking: the project reports 0.2 s for a one-line change in 3.6 million lines.
- Tools: `check`, `test`, `build`, `run`, `lint`, `bench`, `profile`, `map` and `show` (to look up code), `guide`, `rewrite`, a
  language server, package management with **capabilities that a dependency must be granted** (file system, network, FFI).
- Optimised builds: `--release`, link-time and profile-guided optimisation. Hot reload of a running program.
- Not there yet (its own list): no imports (full paths), no `dyn`, no associated types, no operator overloading, no `as`.

## For agents

`blood guide` prints a short guide written for coding agents (about 2 KB), `blood guide std` the standard library with exact
signatures (5 KB), and there are topics for language, ownership, effects, testing, UI, traps and more. The installer also ships a
skill file. A new project gets an `AGENTS.md`. This is unusual, and it is the reason a model that never saw Blood can be taught it
inside a small context.

## What this means for untildone

### 1. Blood as the only language the model writes (branch `blood`)

The owner's decision: the harness makes the model write Blood only. The branch `blood` does that. Where the tools of Blood are
installed, these rules are on (each can be switched off alone with `UNTILDONE_WITHOUT`, see [BENCH.md](BENCH.md)):

| Rule | What the harness does | Promise |
|---|---|---|
| `runs-blood` | knows a `.blood` file as a program: starts it with `blood run FILE -- ARGS`, compares it with the person's examples, runs `*_tests.blood` with `blood test` | P140 |
| `only-blood` | refuses a new program in another language with the name to take instead; puts Blood's own guide for agents at the head of the briefing | P141 |
| `blood-reads` | the least proof of a Blood file is that the compiler reads it (`blood check` in a package, a run with nothing to read for a file alone) | P143 |
| `shown-program` | shows one complete, working Blood program first, and of the guide's overview only its laws | P145 |
| `as-told` | writes what the compiler says exactly (`let` for `let mut`, `.` for `::`, `.to_T()` for `as T`, no `&`, `"` for `'`, `mut` at a call, `.clone()` on what a callee keeps), without a turn | P144 |
| `mend-line` | when the compiler names a line, asks the model for that line only (works for Go, C and Python syntax errors too) | P142 |
| `looked-up` | looks up what the refused line names in Blood's own library (`blood show --sig`, `blood map`) and shows the declarations with the refusal; says how a number becomes text | P146 |
| `moved-on` | a turn after which the compiler stops farther down the file does not use up the attempt | P147 |
| `same-braces` | a line asked for alone must keep its `{` `}`, or the model is asked again | P148 |
| `passed-on` | a failure nobody handles goes to the caller: the `fails { … }` of the function, `?` behind the call, `_ => ?` in a `catch`; without a turn | P149 |

**What was measured** (FrogNano 4B, 4-bit, on a 4-core machine without a graphics card; 10 minutes per app; one run per app;
the unseen checks decide). Raw rows; with one run per app these are observations, not rates.

| Harness | Apps run | Really right | What happened |
|---|---|---|---|
| unchanged (did not know `.blood`) | 3 of 6 | 0 | two ended "done, but not everything was checked" with files that are no Blood at all (one was seven lines of English); `test -s` was their only proof |
| `runs-blood` + `only-blood` | 3 of 6 | 0 | the compiler refused every version; the model wrote the whole file again each time (130 to 150 s) with the same `Vec::new()` in it; one app ended "done" on `test -s` again |
| + `mend-line`, asked once | 1 of 6, stopped | 0 | of three lines asked for, two came back unchanged and one came back as another line of the file |
| six rules (to `mend-line`) | 6 of 6 | 0 | 9 to 15 turns in 10 minutes where there were 2 to 4; the harness wrote the Rust spellings away; one program (roman) was accepted by the compiler; one false "done" from a bug in our own check, fixed |
| the same, one app with 30 minutes | 1 | 0 | after 26 minutes the compiler still refused the same call, `std.text.repeat(' ', pad)` |
| + `looked-up` | 6 of 6 | 0 | columns compiled, ran and printed its first row in the right shape; no false "done"; two flaws of the harness found and fixed (`moved-on`, `same-braces`) |
| all rules, quiet machine | 6 of 6 | 0 | roman finished by itself in 334 s: right for every right input, its own tests pass, but no error for the wrong inputs 0 and `abc` (3 of 5 unseen lines pass); csvjson compiled, 2 of 5 lines pass; the other four ran out of time |
| + wider `as-told`, `passed-on` | 6 of 6 | 0 | logstats: first draft accepted after one change by the harness, done in 305 s with exit 4, wrong by one column; 19 changes by the harness (12 before), 9 whole files by the model (14 before); the other five ran out of time |

The same model on the same six apps in Python, with the same harness: about 5 of 12 runs really right
([EXPERIMENTS.md](EXPERIMENTS.md)).

**What we learned**

- A 4B model writes Blood as Rust with a Blood frame around it. Blood's guide is written for a strong model: five laws in five
  lines. The small model reads "`.` not `::`" and writes `::`.
- It imitates far better than it follows rules. With one whole Blood program in view, the frame, the lists and the output of its
  drafts were Blood.
- Blood's compiler messages are exact ("`let mut` was removed; write `let` instead"). The model does not apply them reliably, even
  when asked for the one line. A program can: that is the rule `as-told`.
- After the spelling comes the library: the model does not know how to repeat a text or read a number, and gropes for names. More
  time does not help (30 minutes: the same wall). Blood's tools know the answer, so the harness asks them and shows it
  (`looked-up`). With that, a program compiled and ran for the first time.
- Of 88 compiler refusals that the model was asked to repair, 30 were a type that did not fit and 19 a method that does not
  exist. That is where the work is.
- The compiler does guide, when a program gets that far: the one program that finished (roman) was made to handle a failed parse
  and to cover every case of it, by two refusals that Python would not have given. But it guides a model that follows; this one
  follows only when the harness turns the refusal into something to copy.
- The honest answer to "does Blood-only beat a free choice of language?": **no, not with this model.** 0 of 31 finished Blood
  runs are really right, against 5 of 12 in Python. Python is what a small model knows. A Blood-only harness needs a model that
  was trained on Blood, or a larger one.

Two things were tried after that verdict, both asked for by the project owner. A grammar for the model server
(`docs/grammar/blood.gbnf`): it works and costs no speed, and removes only what `as-told` already writes. And more conversions
of Rust into Blood, from what the compiler says (`as-told` wider, `passed-on`): they work, one app compiled on its first draft
for the first time, and still 0 of 6 pass. Both are in [EXPERIMENTS.md](EXPERIMENTS.md).

The next try is prepared and not run: teaching the model Blood. `train/` holds 5,810 training examples made from Blood's own
repository (40 whole programs proven by 173 test cases, 7,371 one-line repairs judged by the compiler, library facts,
functions, tests) and the scripts that train an adapter on a Mac and convert it for llama.cpp. See `train/README.md`.

What would make it fair to try again: a model fine-tuned on Blood; a larger local model (the guide is written for one); more
example programs chosen by the kind of task. More time alone did not help: 30 minutes for one app ended at the same wall.

### 2. Blood as the language of untildone itself

The owner's plan: if the Blood test is successful, untildone itself is rewritten in Blood.

That test has not been successful (see above): the condition is not met. The two questions are also different ones: whether a small model can write
Blood says little about whether untildone can be written in it. For that second question, here is what we know.

What untildone needs, and whether Blood has it:

| Need | In Blood | Note |
|---|---|---|
| Start, watch and kill processes and their groups | `std.sys.Process` (spawn in a group, kill, signals) | read in the source, not tried |
| File locks | `std.sys.Fs.lock` | read in the source, not tried |
| Talk to a local model server over HTTP with streaming | `http` client with server-sent events | docs; TLS is unaudited, but a local server needs none |
| JSON, files, atomic writes | `std.json`, `std.sys.Fs` | JSON and files tried |
| Patterns with look-behind (the engine has 143 patterns, 45 look-behinds) | `regex` with a separate PCRE engine | docs |
| Terminal UI | `tui` | builds and draws on Linux |
| Command line with help and completion | `cli` | docs |
| A web front end later | `http` server, `html`, WebAssembly UI | docs |
| Tests of a supervisor without real waiting | services replaced in tests, simulated tasks and clock | docs; a real advantage over Go |
| Binaries for Mac, Linux, Windows | Mac arm64 and Linux solid, Windows experimental, Intel Mac without CI; cross-building from Linux failed here | Go builds all of them today |
| Stability | pre-alpha, no compatibility promise | the main risk |

The size of the work: the engine is 26,300 lines of Go with 14,300 lines of Go tests, the terminal UI another 6,700. The 4,500
lines of contract tests in `tests/spec` test the finished program from the outside and would carry over unchanged: an engine in
Blood has to pass them and nothing else. That is what keeps this door open.

Our advice: do not move the engine now. Go gives one binary on every platform today, and Blood says of itself that it will break
before 1.0. A sensible first step, when the owner wants it, is one small command in Blood behind the same contract tests (for
example `untildone status`), on Mac and Linux only. It would show the real cost of a port in a week, without betting the project.

## Sources

The repository at version 0.0.25: `README.md`, `docs/targets.md`, `pkg/README.md`, `apps/README.md`, `pkg/ui/README.md`,
`pkg/tui/README.md`, `std/cli/lib.blood`, and the output of `blood guide`, `blood guide std` and `blood guide traps`.
