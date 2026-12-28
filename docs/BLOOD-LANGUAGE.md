# The Blood language and its repository: a factual reference

**Summary**

1. Blood is a compiled, statically typed, general-purpose language. It has no garbage collector. It checks ownership like Rust, but nobody writes lifetimes.
2. The repository holds the compiler, the runtime, the standard library, 91 package folders, 24 programs, the website and the editor plugins. About 4.6 million lines are Blood; roughly half of those are tests.
3. The compiler is written in Blood. It emits LLVM IR, which Clang compiles and links. It also has its own fast backends for development builds and a VM.
4. Version 0.0.25 is "early pre-alpha". The project promises no backward compatibility before 1.0. The next release already lists hundreds of migration rules.
5. What sets the language apart: every function declares the outside services it uses (`needs`) and the errors it raises (`fails`). The compiler checks both. Tests swap the services for fakes.
6. Property tests with shrinking and replay, virtual time, in-memory files, and compile-time evaluation are built in.
7. Work here proved: command-line programs, a terminal UI, an HTTP server, a streaming SSE client, child processes with timeouts and group kill, signals, file locks, JSON, C interop, and WebAssembly output.
8. Not proved here: native windows (no display, missing headers), macOS, Windows, mobile.
9. A hello-world binary is 107 KB and builds in 0.7 s. A 110-line program checks in 0.44 s cold, 0.03 s after an edit, and builds for release in 0.7 s after an edit.
10. Building needs Clang on the machine. Checking does not.
11. Cross-compiling from this Linux machine worked only for WebAssembly. Linux arm64, musl, macOS and Windows all failed for lack of a sysroot, SDK or linker.
12. The error messages are written for people and models who know Rust: they name the Rust habit and give the Blood spelling. A few common mistakes get no hint.
13. The ownership checker still accepts some wrong programs. One was reproduced here (section 6).
14. There is no formatter, no package registry, no completion or rename in the language server, and no outside pull requests.
15. Everything an untildone-like harness needs exists on Linux x86-64. The largest gap against Go is one machine producing binaries for every platform.

**How to read the marks.** "Verified" means it was run or checked here with `blood` 0.0.25 on Linux x86-64, 28 December 2026, or counted in the files. "Docs" means from the documents, not verified. Paths without a leading slash are in Blood's repository (`anomalyco/blood`). The trial programs named here (`clidemo/`, `tui/`, `sse/`, `sup/`, `web/`, `lang/`, `ffi/`, `alias.blood` and others) are in `docs/blood-trials/` of this repository, source only.
The checkout is the development branch, which is ahead of 0.0.25. Where they differ, this file says so. Measurements already in [BLOOD.md](BLOOD.md) (what a 4B model does with Blood in this harness) are not repeated.

## 1. What the repository contains
### 1.1 Top-level folders
Verified by counting files (`find`, `wc`). Lines include comments and blank lines. Test lines are lines in `*_tests.blood` files.

| Folder | Files | Blood lines | of which tests | `test` blocks | What it holds |
|---|---|---|---|---|---|
| `compiler/` | 2,389 | 1,865,564 | 1,100,997 | 19,309 | The compiler, linter, language server, test runner, package manager |
| `std/` | 677 | 548,217 | 287,644 | 5,588 | Standard library and runtime (`std/rt`) |
| `pkg/` | 2,813 | 1,669,614 | 827,815 | 14,072 | Blood's own packages: 91 folders, 122 manifests |
| `apps/` | 607 | 390,840 | 142,729 | 3,075 | 24 programs |
| `examples/` | 38 | 2,029 | 526 | 8 | 4 standalone examples |
| `tools/` | 724 | 55,511 | 9,817 | 288 | Conformance harnesses, fuzzers, installers, release scripts |
| `bench/` | 181 | 27,355 | 5,764 | 115 | Benchmarks against other languages and tools |
| `site/` | 189 | 47,335 | 266 | 13 | Source of blood-lang.org |
| `docs/` | 58 | 833 | 175 | 12 | Guides, targets, style, invariants, releasing |
| `editors/` | 33 | 21 | 0 | 0 | Neovim, Sublime Text, TextMate (VS Code), Tree-sitter, Zed |
| `skills/` | 21 | 1,621 | 61 | 52 | A skill for coding agents: `SKILL.md`, references, examples |
| `releases/` | 10 | 0 | 0 | 0 | Release notes 0.0.19 to 0.0.25, pending notes, migrations |
| `.github/` | 47 | 0 | 0 | 0 | 17 workflows, security policy, code owners |

Other languages in the tree (verified): C 88,877 lines and Objective-C 25,799 (nearly all window hosts in `pkg/ui`), shell 38,553, C headers 14,442, JavaScript 14,674, PowerShell 11,118, Java 5,046 (Android host), Rust 3,042 and Go 1,078 (benchmark rivals). `compiler/` and `std/` contain no C.

### 1.2 The compiler
Written in Blood; it compiles itself, starting from a pinned earlier release (`tools/bootstrap-members.txt`, `.github/release/seed.json`). Main parts, by folder:

| Stage | Folders | Lines (rounded) |
|---|---|---|
| Parsing, names | `syntax`, `ingest`, `resolve` | 106k |
| Types, services, errors | `check` | 169k |
| Ownership and lifetimes | `own`, `cfg` | 166k |
| Bounds and overflow proofs, to remove run-time checks | `prove` | 85k |
| Code generation through LLVM IR | `emit`, `llvm`, `codegen` | 379k |
| Own backends for development builds | `dev`, `dev_x64`, `dev_arm64`, `asm` | 56k |
| Compile-time evaluation, VM | `eval`, `bir` | 127k |
| Incremental queries, cache | `query`, `store_v2` | 173k |
| Command line, packages, tests | `drive`, `drive_core`, `runner` | 406k |
| Linking, lint, language server, messages, source printing, rewrites | `link`, `lint`, `lsp`, `diag`, `print`, `rewrite` | 133k |

### 1.3 The standard library (`std.*`)
Sizes are non-test lines, counted here. "Used" means a program here used it.

| Area | Lines | What it offers |
|---|---|---|
| `std.sys` | 47,805 | Files, processes, network, DNS, polling, io_uring, signals, clocks, terminal mode, TLS roots (used) |
| `std.rt` | 44,790 | The runtime: allocator, threads, traps, stack traces |
| `std.compress` | 18,478 | Deflate, gzip, Zstandard |
| `std.json` | 13,192 | Derived encode and decode, cursor, tree, patch, schema, writer (used) |
| `std.crypto` | 12,842 | AES-GCM, ChaCha20-Poly1305, Ed25519, X25519, SHA-1/2/3, BLAKE2, HMAC, HKDF, Argon2, scrypt, PBKDF2. Unaudited |
| `std.cli` | 11,133 | Command-line parser derived from types (used) |
| `std.meta` | 8,465 | Compile-time reflection, for writing derives |
| `std.os` | 8,075 | Arguments, file descriptors, libc bindings (used) |
| `std.sim` | 7,900 | Simulated environment, file system and network with faults |
| `std.sync` | 6,873 | Mutex, channel, semaphore, atomics, latch, barrier, shared counters (used) |
| `std.text` | 5,119 | Unicode text, characters, trimming, splitting (used) |
| `std.url` | 4,651 | WHATWG URLs and international domains |
| `std.map`, `std.btree`, `std.vec` | 4,924 | Map, OrderedMap, SecureMap, Set, B-tree map and set, deque, non-empty vector (used) |
| `std.math`, `std.algebra`, `std.bigint` | 4,193 | Float functions, algebra traits, big integers |
| `std.test` | 2,981 | In-memory files, temporary folders, fakes (used) |
| `std.enc` | 2,899 | Hex, base32, base64, percent encoding |
| `std.bytes`, `std.bit`, `std.io` | 4,954 | Byte buffers, bit work, readers and writers (used) |
| `std.perf` | 1,903 | Benchmark timing and statistics |
| `std.bind` | 1,599 | Binary layouts: pack and unpack |
| `std.parse` | 1,120 | Parser pieces |
| `std.mem` | 942 | `Box`, `Arena`, memory maps |
| `std.tape` | 809 | The random source behind property tests (used) |
| `std.path`, `std.utf16`, `std.hot`, `std.mime`, `std.heap`, `std.ffi`, `std.patch`, `std.cpu`, `std.cell`, `std.ws` | 3,641 | Paths, UTF-16, hot-reload state, MIME types, heaps, C types, patches, CPU features, cells, whitespace |

Single files at the root of `std`: `arena`, `asserts`, `bits`, `draw`, `gen`, `hash` (BLAKE3), `hash_fast`, `iter`, `log`, `num`, `option`, `ord`, `rand`, `result`, `simd`, `slot_map`, `soa`, `sort`, `tasks`, `time`, `tuple`, `unicode`, `uuid`, `worklist`.

### 1.4 The packages (`pkg/`)
Descriptions are from `pkg/README.md`; "early" is the project's own mark for the least tested. Line counts are ours and include tests.

**Verified:** every package folder was tried: added to an empty program with `blood pkg add` at tag v0.0.25 and checked with `blood check`. 87 of 91 passed (section 6.3 lists the 4 others). That shows they resolve and compile as dependencies. It does not test what they do.

**Data formats**

| Package | What it does | Lines | Package | What it does | Lines |
|---|---|---|---|---|---|
| `arrow` (early) | Apache Arrow arrays, compute, IPC files | 13,989 | `msgpack` (early) | MessagePack | 7,639 |
| `cbor` (early) | CBOR | 8,570 | `parquet` (early) | Reads Parquet | 9,959 |
| `config` | Settings from `.env` and TOML; keeps secrets out of errors | 4,588 | `pdf` | Reads, splits, merges PDFs; extracts raw text | 9,122 |
| `csv` | CSV and TSV | 9,038 | `proto` | Protobuf and its code generator | 22,065 |
| `gguf` (early) | Headers and metadata of GGUF model files | 2,745 | `semver` (early) | Semantic versions | 2,763 |
| `html` (early) | HTML entities, escaping, a builder | 19,272 | `toml` | Parses and edits TOML, keeps comments | 14,389 |
| `md` | Markdown to HTML or terminal text | 12,400 | `xml` | Streams XML 1.0 | 5,250 |
| `mermaid` | Mermaid diagrams to SVG | 26,555 | `yaml` (early) | YAML 1.2.2 | 7,074 |

**Compression and archives:** `brotli` 5,981; `lz4` (early) 5,344; `snappy` (early) 4,784; `tar` 7,057; `xz` (early) 2,615; `zip` 5,603.

**Databases**

| Package | What it does | Lines | Package | What it does | Lines |
|---|---|---|---|---|---|
| `bsqlite` | Reads and writes SQLite 3 files; a rewrite in Blood, not a binding | 224,379 | `redis` (early) | Redis client | 10,962 |
| `kv` | Embedded key-value store | 30,636 | `sql`, `sql.sqlite`, `sql.pg` | One interface over the two SQL databases | 36,513 |
| `pg` | PostgreSQL client | 15,656 |  |  |   |

**Networking**

| Package | What it does | Lines | Package | What it does | Lines |
|---|---|---|---|---|---|
| `http` | HTTP/1.1 and HTTP/2 client and server, routes, OpenAPI, SSE, WebSockets; `http.tls` for HTTPS, `http.h3` (early) | 169,759 | `mcp` (early) | Model Context Protocol server, with a stdio transport | 5,186 |
| `grpc` | gRPC clients and servers | 24,479 | `quic` (early) | QUIC, through the C library ngtcp2 and OpenSSL | 5,669 |
| `jsonrpc` (early) | JSON-RPC 2.0 | 6,059 | `tls` | TLS 1.3 in Blood, unaudited; `tls.openssl` (early) uses OpenSSL 3 on Linux | 38,120 |
| `jwt` (early) | JSON Web Tokens | 4,740 |  |  |   |

**Text and search**

| Package | What it does | Lines | Package | What it does | Lines |
|---|---|---|---|---|---|
| `ansi` | Finds terminal control sequences | 1,868 | `regex` | Linear-time engine, and a PCRE-style one | 51,542 |
| `diff` | Diffs, patches, three-way merge | 11,381 | `syntax` | Lexer for highlighting ten languages | 11,337 |
| `fuzzy` | Scored fuzzy matching | 8,643 | `tree_sitter` | Runs Tree-sitter grammars | 16,168 |
| `grammar` | Limits a model's output to a JSON Schema, regex or EBNF grammar; also a C library | 35,138 |  |  |   |

**Collections and numbers**

| Package | What it does | Lines | Package | What it does | Lines |
|---|---|---|---|---|---|
| `bitmap` (early) | Roaring bitmaps | 8,439 | `pool` | Bounded resource pools | 1,980 |
| `blas` (early) | Vector and matrix routines | 2,564 | `ratelimit` (early) | Rate limits | 6,828 |
| `cache` (early) | LRU and TinyLFU caches with expiry | 9,422 | `rational` (early) | Exact fractions | 4,676 |
| `decimal` (early) | Exact decimals for money | 4,250 | `schedule` | Retry, backoff, jitter, cron | 7,078 |
| `graph` (early) | Graphs and shortest paths | 10,047 | `sketch` (early) | Bloom filters, HyperLogLog, Count-Min, KLL | 5,178 |
| `kmeans` | k-means clustering | 5,811 | `trie` (early) | Radix tries, IP routing tables | 7,785 |
| `math` | 2D and 3D vectors, matrices; `math.tex` lays out LaTeX math | 21,760 | `uint` (early) | 128, 256 and 512-bit integers | 5,937 |

**Cryptography (all unaudited, all early):** `crypto` 2,527 (a replaceable crypto service, with an OpenSSL version); `bls` 2,221 and `kzg` 3,833 (through the C library `blst`); `merkle` 2,329; `secp256k1` 1,593 (through `libsecp256k1`).

**Interfaces**

| Package | What it does | Lines | Package | What it does | Lines |
|---|---|---|---|---|---|
| `ui` | Native windows; sub-packages `ui.app`, `ui.desktop`, `ui.terminal`, `ui.web`, `ui.android` | 223,791 | `vt` | A terminal emulator without a window | 55,268 |
| `tui` | Full-screen and inline terminal apps | 26,404 | `pty` | Starts programs in a pseudo-terminal | 3,937 |
| `terminal` | Terminal screens, input decoding, drawing; under `tui` | 39,086 |  |  |   |

**Graphics, audio, time**

| Package | What it does | Lines | Package | What it does | Lines |
|---|---|---|---|---|---|
| `audio` | Sound synthesis and effects | 37,316 | `image` | Decodes, resizes, encodes images | 52,058 |
| `color` | Color spaces, LUTs | 2,768 | `materials`, `motion`, `noise`, `timeline` | Surfaces; springs and easing; procedural noise; frame timing | 9,220 together |
| `ffv1` (early) | FFV1 lossless video frames | 7,862 | `shader` | WGSL shaders that also run on the CPU | 10,348 |
| `flac` (early) | FLAC audio | 8,206 | `svg` | Parses and draws SVG on the CPU | 9,553 |
| `gpu` | Pieces for GPU hosts, with a simulator for tests | 4,567 | `time` | Time zones | 3,233 |

**Systems and testing**

| Package | What it does | Lines | Package | What it does | Lines |
|---|---|---|---|---|---|
| `abi` | C, Metal, WGSL and HLSL headers from Blood structs | 10,699 | `lua` (early) | Sandboxed Lua 5.1 interpreter | 12,161 |
| `binfmt` | ELF, Mach-O, PE, DWARF | 15,003 | `metrics` (early), `otel` (early) | Prometheus; OpenTelemetry | 5,211; 13,134 |
| `core` (published as `blood_core`) | Shared types for caches and snapshots | 1,657 | `verify` | Property tests, model checking, simulation | 25,527 |
| `git` (early) | Reads a local Git repository. Read-only: no commit, no push | 18,321 | `walk` | Walks folders, obeys `.gitignore` | 12,631 |
| `jni` (early), `objc` | Java and Objective-C interop | 1,007; 2,518 | `watch` | Watches folders for changes on Linux, macOS, Windows | 22,620 |
| `log` | Sends `std.Log` to stderr, files or memory | 6,213 |  |  |   |

### 1.5 The programs (`apps/`)
From `apps/README.md`; not each built here.

| Program | What it is | Program | What it is |
|---|---|---|---|
| `bawk2` | awk | `bjq` | jq-style JSON filters |
| `bbat` | `cat` with highlighting | `blood-loc` | Line counter |
| `bbench` | Benchmark runner | `blood-sd` | Find and replace |
| `bcsv` | CSV tool | `blood-tools` | Switches a system to these tools |
| `bdev` | The repository's own developer tool | `bmd` | Markdown viewer |
| `bdiff` | diff and patch | `bpm` | Process list |
| `bdu` | Disk usage | `bproto` | Protobuf generator |
| `bfd` | `fd` file finder | `bsed` | sed |
| `bfzf` | Fuzzy filter, not interactive | `bsort` | sort |
| `bgrep` | grep with ripgrep's flags and output | `bsqlite` | SQL script runner |
| `bhash` | BLAKE3 and SHA-256 sums | `bterm` | Terminal application in a native window |
| `btoml` | TOML query and edit | `bwc` | wc |

### 1.6 Examples, tools, benchmarks, editors, docs
- `examples/`: `c-library` (call C), `c-host` (C calls Blood), `easyracer` (structured concurrency), `llm-gateway` (a streaming reverse proxy for language models). Three were built and run here: both C examples, and `llm-gateway`, which passed its own load test with 64 streams (`PASS streams=64 peak=64 workers=4 elapsed_ms=3004`). Its manifest was rewritten here to fetch `http` as a package.
- `tools/`: `bconform` (tests built programs), `binsec` and `ctgrind` (constant-time checks), `bsqlite-trust` (libFuzzer), `diff-fuzz` (compares the backends), `tls-bogo`, `tls-limbo`, `wycheproof` (outside test vectors for TLS and crypto), `blood-swift` (Swift packages from Blood), `blood-suggest`, `ui-preview`, installers, release scripts.
- `bench/`: 1brc, bsqlite, compress, concurrency-arena, everyday, ingress, io-uring, jsonbench, scheduler-eval, tasks, tui-stack, ui, wasm, zoekt. None was run here, so no speed comparison with other languages is given.
- `editors/`: syntax highlighting for five editors, plus setup for the language server.
- `docs/`: 14 guide cards (also printed by `blood guide`), `targets.md`, `style.md`, `blood-defaults.md`, `invariants.md`, `releasing.md`, `compiler-workflow.md`, `windows-bootstrap.md`, and 16 ownership rules with example files (`docs/features/`).

### 1.7 Tests and CI
- Tests are `test "name" { }` blocks next to the code, run by `blood test`. There are about 42,500 of them (verified by count). They were not run here as a whole.
- `.github/workflows/` has 17 workflows. `ci.yml` alone is 2,338 lines. They cover Linux x86-64, macOS arm64 and Windows x64.
- The comment in `ci.yml` says a compiler build peaks near 10 GB of memory and focused tests near 12.4 GB (docs).
- CI also builds the compiler with itself, tests packages from a clean install, and guards measured baselines (docs).

### 1.8 Who, licence, versions, promises
| Question | Answer | Source |
|---|---|---|
| Maker | Anomaly (GitHub `anomalyco`) | `LICENSE`, verified |
| People named | `@thdxr` (Dax) and `@kitlangton` (Kit) own `.github/` | `CODEOWNERS`, verified |
| Licence | MIT, 2026 | `LICENSE`, verified |
| Outside code | "We're not taking outside pull requests." Issues are welcome | `README.md` |
| Public releases | 0.0.19 (first public) to 0.0.25; 0.0.26 is pending | `releases/`, verified |
| Dates of releases | Not in the files | not verified |
| Speed of change | Change numbers go from about #1178 in the 0.0.20 notes to #10555 at the checkout | verified in files |
| Compatibility | None before 1.0. Only the latest release gets fixes | `README.md`, `SECURITY.md` |

What recent releases broke (from `releases/`, not each tested):

| Release | Main breaks |
|---|---|
| 0.0.21 | `Mutex.with_try` removed; changes in `std.meta` |
| 0.0.22 | Private fields can no longer be read from other packages |
| 0.0.23 | Cache moved; HTML builder moved from `http` to `html`; a loop bug that made 0.0.21 and 0.0.22 produce wrong code was fixed |
| 0.0.24 | 135 lines of migration rules; HTTP pool and request types removed |
| 0.0.25 | Fixes for five regressions |
| 0.0.26 (pending) | A 733-line migration file; many renames; `blood daemon` removed; a pattern written `{ CONST }` changes meaning without an error |

Older syntax that is gone: `let mut`, `as` casts, `recur`, `region`, `copy struct`, closures between pipes. `blood rewrite --to VERSION` applies the bundled migrations (docs).

## 2. The language
Every example in this section is **verified**: it is code that passed `blood test` or was run here, taken from `lang/src/` (package `book`) or the folder named beside it. Last run: 20 tests, 19 passed, and 1 failed on purpose (2.13).

### 2.1 Values and types
Integers are `i8` to `i64` and `u8` to `u64`; floats are `f32` and `f64`. There is no `int`, no `usize`, no `as`. Arithmetic is checked in every build; overflow stops the program. Conversions are methods. `to_u64()` on a negative number wraps without an error, and float to integer truncates.
```blood
assert 200u8.wrapping_add(100) == 44
assert (-4i64).to_u64() == 18446744073709551612
assert 3.9f64.to_u8() == 3
assert 'a' == 97u8                       // a character literal is a byte
```

Compound types: `Vec<T>`, `Map<K, V>`, `Set<T>`, `Option<T>`, `Result<T, E>`, tuples, fixed arrays `[u64; 3]`, borrowed slices `[T]`. `str` is UTF-8 text; up to 23 bytes need no allocation (docs). There is no null.

### 2.2 Text
Text is interpolated with `$name` or `${expr}`. There is no `+` on text. A dollar sign is `$$`. Raw text is `r#"..."#`. Slices are by byte.
```blood
let name = "Ada"
let xs: Vec<u64> = [1, 2]
assert "hi $name, ${xs.len()} items" == "hi Ada, 2 items"
```

### 2.3 Structs, enums, derives
Fields can have defaults. Enum variants can hold data and are written `.Name` where the type is known. `@derive` writes code from the type.
```blood
@derive(Eq, Show, std.Json)
pub struct Line { sku: str, qty: u64 = 1 }
pub enum Shape { Dot, Circle { r: u64 }, Rect { w: u64, h: u64 } }
assert std.json.encode(Line { sku: "x" }) == r#"{"sku":"x","qty":1}"#
```

C-style unions exist for C interop: `@repr(C, union) struct Bits { f: f32, u: u32 }`.

### 2.4 Refined types
A type can carry a condition. `Percent.check(n)` gives an `Option`.
```blood
pub type Percent = u64 where self <= 100
assert Percent.check(101) is .None
```

### 2.5 Traits and generics
Traits have methods and default bodies. Generics are bounded by traits. Missing, by design (docs): associated types, generic trait methods, dynamic dispatch (`dyn`), operator overloading apart from equality and order.
```blood
pub trait Area { fn area(s: Self) -> u64 }
impl Area for Square { fn area(s: Square) -> u64 { s.side * s.side } }
pub fn total<T: Area>(xs: Vec<T>) -> u64 { let sum = 0; for x in xs { sum += x.area() }; sum }
```

Methods outside traits are plain functions named after the type: `fn Shape.name(s: Shape) -> str`.

### 2.6 Pattern matching
`match` must cover every case; the compiler names the missing one. Arms can have guards. `is` tests a pattern in a condition. `let ... else` leaves early.
```blood
match s {
    .Dot => 0
    .Circle(r) if r > 10 => 999
    .Circle(r) => 3 * r * r
    .Rect { w, h } => w * h
}
if o is .Some(v) { assert v == 4 }
let .Some(w) = o else { return }
```

### 2.7 Mutability and ownership
`let` is always changeable; there is no `let mut`. A parameter is a read-only borrow by default. `mut` lets the function change it. `move` hands it over. The caller writes `mut` and `move` too. Rust's `&` does not exist.
```blood
fn add(mut v: Vec<str>, s: str) { v.push(s.clone()) }
fn eat(move v: Vec<str>) -> u64 { v.len() }
fn head(s: str) -> view str { s[0..1] }      // a borrowed result; no lifetime is written
let v: Vec<str> = []
add(mut v, "a"); assert eat(move v) == 1
```

The compiler works out where a borrowed result can point. It refused all of these here: using a value after `move` (`use_after_move`), pushing to a vector while a view of it is live (`live_view`), returning a view of a local text built at run time (`view_escapes`), two parallel tasks changing one variable (`worker_violation`). Each message named the variable. Its gaps are in section 6.

Copying can be silent: storing a borrowed value in a collection clones it. `blood profile` and lints point to such copies (docs: `references/traps.md`).

### 2.8 Linear types
A `linear` value must be used up exactly once. File handles, child processes and signal watchers are linear. In the trial program `sup`, the compiler refused two real leaks on error paths; `defer` fixed them.
```blood
pub linear struct Ticket { id: u64 }
pub fn Ticket.close(move t: Ticket) -> u64 { let Ticket { id } = move t; id }
```

### 2.9 Failures
There are no exceptions that skip the signature. A function lists its errors after `fails`. `?` passes an error up, `??` gives a fallback, `try { } catch { }` handles each kind, and `try expr` turns it into a `Result`. The compiler refuses a call whose failure is ignored.
```blood
pub fn checked(n: u64) -> u64 fails { TooBig } {
    if n > 100 { fail TooBig { n } }
    n
}
assert (checked(500) ?? 7) == 7
let msg = try { "${checked(500)?}" } catch { TooBig { n } => "too big: $n" }
```

Programming mistakes, such as an index out of range, are "traps": they end the program with a message, a stack trace and exit code 101 (verified). An unhandled failure in `main` prints only the type, for example `blood failure: std.Malformed`, and exits 1 (verified).

### 2.10 Services: `needs` and `provide`
Files, network, clock, processes and random numbers are services. A function that touches one says so with `needs`. `main` provides the real ones with `provide { std.sys.Host }`. Tests provide fakes. You can define your own services, and layers can wrap each other.
```blood
pub service Greeter { fn greet(name: str) -> str }
pub layer Greeter.Polite: Greeter { fn greet(name: str) -> str { "Good day, $name" } }
pub layer Greeter.Loud: Greeter needs { Greeter } { fn greet(name: str) -> str { "${Greeter.greet(name)}!" } }
pub fn hello() -> str needs { Greeter } { Greeter.greet("Ada") }
test "layers" { provide { Greeter.Polite, Greeter.Loud } { assert hello() == "Good day, Ada!" } }

provide { std.sys.MemFs } {                 // files in memory, no disk touched
    std.sys.write_text("n.txt", "50\n")?
    assert page_size() == 50
}
```

This also governs packages. A downloaded package gets no access to files, network or C unless your manifest grants it (section 3.3).

### 2.11 Contracts
`requires` and `ensures` are checked at run time; they are not proofs (`SECURITY.md`).
```blood
pub fn half(n: u64) -> u64 requires n % 2 == 0 ensures { r => r * 2 == n } { n / 2 }
```

`@budget(max_heap_allocs: 0)` limits steps, allocations or copies; going over stops the program (docs). `@overflow(wrap)` makes arithmetic wrap inside one function. Both attributes were used here and passed.

### 2.12 Closures and iteration
A closure is `{ x => ... }` and can follow the call. Loops are `for`, `while` and `loop`; `loop` can carry state. A closure that captures variables cannot be stored in a struct (docs). `Map` cannot be used in `for`; it has `for_each` (docs). There is no `.iter()`, `.first()` or `.last()` on `Vec`.
```blood
let big = xs.filter { x => x > 3 }
assert xs.map { x => x * 2 }.fold(0u64) { a, b => a + b } == 32
for x in mut xs { x += 1 }
let s = loop (i: u64 = 0, acc: u64 = 0) { if i > 4 { break acc }; continue(i + 1, acc + i) }
```

`defer` runs at the end of its block, on every way out. `errdefer` runs only on failure (docs).

### 2.13 Tests in the language
Tests sit beside the code. A test with parameters is a property test: Blood generates inputs, shrinks a failure, and prints a token that replays it.
```blood
fn page_count(rows: u64) -> u64 { rows / 25 }
test "all rows fit on the pages" (seed: u64, mut random: std.Tape) {
    let rows = random.pick(1000)
    assert page_count(rows) * 25 >= rows
}
```

Verified: this fails as it should. Seed 0 found 535 rows, shrank it to 1 row, and printed `--replay 'bt1_...'`. `blood test --fuzz` ran here on the same test and also failed as it should. `pkg/verify` adds model checking and simulation (docs). `std.sim` simulates files and networks with faults (docs).

### 2.14 Concurrency
There is no `async` or `await`. Tasks are structured: `all`, `race` and `scope`/`fork` wait for their children. The scheduler is a service, so a test can use a deterministic one with virtual time.
```blood
provide { std.tasks.Tasks.Deterministic } {      // this test takes no real time
    let first = race {
        { std.tasks.sleep(std.time.millis(4000))?; "slow" },
        { std.tasks.sleep(std.time.millis(1000))?; "fast" },
    }
    assert first == "fast"
}

provide { std.tasks.PoolTasks } {                // real threads
    assert std.tasks.par_map(xs, { x => x * x }) == [1, 4, 9, 16]
}
```

Also verified: channels, `join_ok`, `with_timeout`, and a mutex through `std.sync.Shared`. There are no actors. No lock-order checking was found.

### 2.15 Memory
No garbage collector, no hidden reference counts (docs: `docs/blood-defaults.md`). A value is freed after its last use. An `Arena` can be provided for a block of code, and allocations inside it go there. Sharing between threads uses explicit counted types.
```blood
provide { std.mem.Arena } { let xs = std.slice.new<u64>(3, 7); assert xs[2] == 7 }
let s = std.sync.Shared.new_mutex<u64>(0)
s.with_mutex { mut n => n += 5 }
s.release_mutex()                                // released by hand
```

### 2.16 Compile-time evaluation and code generation
Any suitable function can fill a constant. There are no inline macros. The only way to generate code is a derive, written in Blood with `std.meta` (example in the repository: `std/bit/bitflags.blood`). Compile-time code stops at 50 million steps by default (docs).
```blood
fn fact(n: u64) -> u64 { if n == 0 { 1 } else { n * fact(n - 1) } }
pub const FACT10: u64 = fact(10)
```

### 2.17 Modules and visibility
A file starts with `namespace a.b`. There are no imports: other names are written in full, such as `std.json.encode`. Everyday names (`Vec`, `Option`, `Map`) are always available. `pub` and `priv` mark visibility. An item with neither mark is public for now; the project plans to reverse this (docs). A private field was refused from another namespace here (`privacy_violation`).
```blood
namespace extra.shop
pub struct Code { priv raw: u64 }
pub fn Code.new(raw: u64) -> Code { Code { raw } }
```

### 2.18 C interop and unsafe code
C functions are declared as an `extern service`. Slices pass as pointer and length. Blood functions can be exported to C. Verified both ways with `ffi/c-library` and `ffi/c-host`; a Blood trap was reported to the C caller as `trap: division_by_zero` and did not kill it.
```blood
extern service Stats {
    fn mean(xs: [f64]) -> f64 = "stats_mean"
    fn each(xs: [f64], visit: fn(f64, mut Above), mut ctx: Above) = "stats_each"
}
```

Unsafe memory access goes through the service `std.Unsafe`. Only `std`, the compiler, and a local package with an `ffi` block may hold it. Verified: `jni` and `objc` were refused as downloaded packages for this reason.

### 2.19 Comments and documentation
`//` is a comment, `///` documents the next item. `/* */` does not exist. `blood show --docs NAME` prints the signature and the text (verified):
```text
pub fn double(n: u64) -> u64
Doubles `n`. Shown by `blood show --docs`.
```

## 3. The toolchain
### 3.1 Commands
"Ran" means it was used here successfully.

| Command | What it does | State here |
|---|---|---|
| `blood new` | Makes a package, library or workspace, with an `AGENTS.md` | ran |
| `blood check` | Types, ownership, services; no Clang needed | ran |
| `blood test` | Runs tests; caches passed ones. `-k`, `--fuzz`, `--replay`, `--engine vm`, sanitizers | ran; `--asan` failed, see 6.3 |
| `blood build` | Program, C library, static library, WebAssembly or LLVM IR | ran |
| `blood run` | Builds and runs a package or one file | ran |
| `blood lint` | Style, dead code, soundness; `--fix` | ran |
| `blood map` | Lists modules and names | ran |
| `blood show` | Shows a symbol: source, signature, docs, callers | ran |
| `blood profile` | Time, memory, allocations of a program | ran; no hardware counters in this VM |
| `blood bench` | Repeats a benchmark, gives median and 95th percentile | ran |
| `blood pkg` | `add`, `remove`, `update`, `lock`, `fetch`, `why`, `info` | `add`, `lock`, `fetch` ran |
| `blood toolchain`, `blood update`, `blood rewrite` | Install and switch versions; update the compiler; apply source migrations | not run |
| `blood lsp` | Language server | ran |
| `blood guide` | Prints 16 reference cards, offline | ran |
| `blood cache prune` | Trims the cache | help only |
| `blood load`, `blood daemon` | Store loading; background process, gone in 0.0.26 | not run |
| `blood fmt` | "formatting is not implemented yet" | ran, refused |

### 3.2 Builds: outputs, sizes, times
All verified here with `nice`, on a shared 4-core machine.

| Program | Check, cold | Check, after an edit | Release build | Release, after an edit | `--dev` build | Release size |
|---|---|---|---|---|---|---|
| hello | 0.24 s | not measured | 0.72 s | not measured | 0.18 s | 106,552 bytes |
| 110 lines: arguments, JSON, maps, files | 0.44 s | 0.03 s | 1.18 s | 0.72 s | 0.35 s | 658,432 bytes |

- An unchanged check or build takes 5 to 9 ms. A cached `blood run FILE` takes 6 ms.
- Tests for the 110-line program take 0.56 s, then 6 ms from the cache.
- Smaller hello: `--opt z` gives 55,648 bytes; `--lto thin` gives 87,656. Development builds are larger: 343,880 bytes.
- Binaries are native and link only to libc. The hello built here needs glibc 2.34 or newer, because it takes the version of the build machine. The project's release builds use a glibc 2.28 sysroot (docs).
- The default is AVX2 (Haswell or newer). `BLOOD_CPU=generic` built a hello without AVX (verified: no `ymm` instructions, against 342 lines with them).
- **Clang 16 or newer is needed** to build, to run and to test natively. Verified: with Clang off the path, `blood check` passed and `blood build` stopped with install instructions. The message offers `blood test --engine vm` for tests without Clang.
- **The cache grows.** Checking 54 small packages, each in its own folder, left 3.7 GB, with a median of 80 MB per project folder. Together with other files it filled this machine's disk during this work.

### 3.3 Packages
- There is no registry. A dependency comes from a path, a Git repository, or `.Blood`, which means Blood's own packages at the compiler's version (docs; `.Blood` verified).
- `package.lock` pins the contents. `blood pkg lock` took 0.7 s for `http`.
- Each dependency lists what it may do. `blood pkg add http` refuses until you write the grants, and prints the exact lines (verified):
```blood
deps: [Dep { name: "http", source: .Blood, caps: [.Clock, .Fs, .Net, .Process, .Random, .Scheduler] }]
grants: [Grant { via: ["http", "schedule"], caps: [.Clock] }
         Grant { via: ["http", "tls"], caps: [.Fs] }
         Grant { via: ["http", "tls.io"], caps: [.Fs, .Net] }]
```

### 3.4 Editor, debugger, sanitizers
- Language server, asked directly here: hover, go to definition, document and workspace symbols, folding. Errors are also sent (docs). Not offered: completion, rename, find references.
- gdb works on a `--dev --symbols` build: breakpoints by function and line, arguments, stack trace (verified).
- Address, thread and undefined-behaviour sanitizers have flags. Address sanitizer did not run here (6.3).

### 3.5 Features for coding agents
| Feature | What exists, exactly | State |
|---|---|---|
| `blood guide` | 16 short cards; `--json` gives `{"topic","text"}` | verified |
| `blood map`, `blood show` | Look up names, signatures, docs, callers without reading files | verified |
| Skill folder | Installed with the compiler in `share/skill/`: `SKILL.md`, references, examples, `std.sig` (every standard signature: 7,086 lines, 523 KB), `pkg.sig` | verified |
| `AGENTS.md` | Written into every new project; three lines that point to `blood guide`, `check` and `test` | verified |
| `--json` | On `check`: `route`, `ok`, `diagnostics`. Each diagnostic is one block of text, **not** separate code, position and fix fields. `lint --json` has structured findings | verified |
| Error codes | Stable words such as `live_view`, `unhandled_failure`, inside the text | verified |
| Typed holes | A `?N: Type` placeholder that reports the names that fit | docs; the form `?ans: str` was refused here |
| `blood explain` | Does not exist | verified |

## 4. Platforms
`docs/targets.md` gives the claims. The last column is what happened here, on Linux x86-64.

| Target | Project's own status | Tried here |
|---|---|---|
| Linux x86-64, glibc | Tested in CI, release binary | works: every program in this file |
| macOS arm64 | Tested in CI, release binary, macOS 15+ | failed: the linker here cannot make Mac programs |
| Linux arm64 | Built and smoke-tested in an emulator | failed: no sysroot |
| Linux musl (static) | Cross-compile | failed: needs `musl-dev` or `BLOOD_MUSL_SYSROOT` |
| Windows x64 | Experimental, tested in CI | failed: no Windows libraries. LLVM IR came out |
| WebAssembly, `wasm32-wasi` | Cross-compile; no system calls linked | works: 5,148 bytes, printed "hello" under Node |
| WebAssembly, browser | Tested in CI through the UI preview | not tried |
| iOS, tvOS, visionOS, watchOS, Mac Catalyst | Static library only, built on a Mac with Xcode | not possible here |
| Windows arm64, macOS x86-64, Android arm64 | Cross-compile only: experimental; no CI; needs the NDK, API 28+ | not tried |
| Embedded, no operating system | Not listed | nothing found |

Windows needs care. `docs/windows-bootstrap.md` says CI built the compiler there on 22 December 2026, and that the UI and full test suites passed only on an earlier compiler. On Windows, `blood toolchain install` and `blood rewrite` do not work (docs). The source has Windows code for file locks (`LockFileEx`), console signals (`SetConsoleCtrlHandler`), file watching and pseudo-terminals (verified by reading, not run).

## 5. Interfaces: command line, terminal, windows, web
| Area | Item | What was done here |
|---|---|---|
| Command line | `std.cli` | works. A derived enum gave subcommands, `--help`, `--version`, short flags, usage errors and zsh completion (`clidemo/`) |
| Terminal UI | `tui`, `tui.kit` | works. The counter drew in a pseudo-terminal, two presses of Enter counted to 2, `q` quit with status 0 (`tui/`, 944,232 bytes) |
| Terminal emulator, browser UI | `vt`, `pty`, `ui.web` | checked as dependencies only |
| Native windows | `ui` | compiles; no window seen. See below |
| HTTP server | `http` | works. 200 with JSON, 404 for a missing note and for an unknown path (`web/`, 811,720 bytes) |
| HTTP client, SSE | `http` | works (`sse/`, 681,448 bytes) |
| HTML | `html.Buffer` | works. A builder that escapes text and attributes; no template language was found |

Command-line parsing, verified:
```blood
@derive(cli.Command)
@cli.Command(name: "todo", version: "0.1.0")
pub enum Todo {
    /// Add an item
    Add { @cli.Command(positional: true) text: str, @cli.Command(short: "p", default: "1") priority: u64 },
    /// List items
    List { all: bool },
}
```

Terminal UI, verified. The program has a state, a `draw` function that rebuilds the view, and an `update` function that receives messages, as in Elm or Bubble Tea:
```blood
fn draw(s: State, mut v: tui.View<Msg>) {
    v.col(tui.Box { padding: .all(1) }) { mut v =>
        v.text("Count: ${s.count}", .{ bold: true })
        v.button("add", "Add one", .Add)
    }
}
```

`tui.kit` has panels, cards, tables, dialogs and feedback pieces; the core has text input, virtual lists and focus (docs). `TestApp` tests a screen without a terminal (verified). The `tui` README names macOS and Linux; Windows code exists under it but was not run.

HTTP server, verified. The routes, the typed client and an in-memory test transport come from one service:
```blood
@derive(http.Api)
service Notes {
    @http.get(path: "/notes/{id}")
    fn get(id: u64) -> Note fails { std.NotFound }
}
```

Native windows (`ui`): Metal on macOS, Vulkan through wgpu-native on Linux, a separate host on Windows, about 20 ready widgets (`pkg/ui/kit`). The counter example built here (952,864 bytes). It exited with `ui linux: built without Wayland/XCB/xkbcommon headers; native window host unavailable`. On Linux it needs several development packages, wgpu-native v29 and a Vulkan driver.

## 6. Weak, missing or risky
### 6.1 Stated by the project
- "The ownership checker is early pre-alpha and still accepts some unsafe programs" (`SECURITY.md`).
- All cryptography and TLS are unaudited, and the project says not to use them in production. TLS is 1.3 only and does not check revoked certificates.
- `Map` uses a predictable hash. Keys chosen by an attacker can make it slow; `SecureMap` exists for that.
- Permission to use C is not a sandbox. A dependency allowed to use C can do anything.
- A compiler bug that produced wrong loops shipped in 0.0.21 and 0.0.22.

### 6.2 A soundness gap reproduced here
`alias.blood` compiles without a warning, in normal and release mode:
```blood
fn bump(mut v: Vec<u64>) -> u64 { v.push(9); v.len() }
fn two(a: Vec<u64>, n: u64) -> u64 { a.len() * 100 + n }
// in main:  let v: Vec<u64> = [1]; two(v, bump(mut v))   prints 202
```

The first argument is borrowed while the second one changes it. The rule "one writer or many readers" forbids this, and Rust refuses it. Close variants were refused: passing `v[0]`, or taking a slice parameter. No memory corruption was seen; the result is just surprising.

### 6.3 What failed here
| Command | What happened |
|---|---|
| `blood build --target` for musl, Linux arm64, macOS, Windows | Missing sysroot, libraries or linker support (section 4) |
| `blood test --asan` | "no Clang with libclang_rt.asan": a package is missing on this machine |
| `blood pkg add jni`, `objc`, then `check` | Refused: they need `std.Unsafe`, which a downloaded package may not have. They work only from a local copy (docs) |
| `blood pkg add core` | Failed: the package is published as `blood_core`, not tried under that name |
| `blood pkg add crypto` | Failed. The folder is in the checkout; it appears to be newer than 0.0.25 |
| `run_status` with a timeout | Kills the whole process group, but loses the output captured so far (documented). Streaming by hand keeps it |

The package sweep: 87 of 91 folders and 10 sub-packages passed. The 4 exceptions are in the table.

### 6.4 Missing
| Missing | Consequence |
|---|---|
| Formatter | Style depends on the writer |
| Package registry | Outside libraries come by Git address only |
| Completion, rename, references in the editor | Editing help is thin |
| Structured diagnostics in JSON | A tool must parse text |
| Dynamic dispatch, associated types, stored capturing closures | Some Rust and Go designs must be rebuilt with enums or services |
| Printing the details of an unhandled failure | `blood failure: std.Malformed` does not say where or what |

### 6.5 People and ecosystem
- The code is made by one company that takes no outside code. Two people are named as owners of the release setup. How many people write it could not be verified: the clone has one commit, and GitHub's API was not available for this repository.
- No package outside this repository was found in it. Popularity and outside use were not checked.
- Another language is also called Blood (`jkindrix/blood`), which can mislead searches and models.
- 4.6 million lines, about half tests, move very fast. A program pinned to one version is stable; following new versions means repeated migrations.

## 7. Facts for the two decisions
### 7.1 A small model that writes Blood
**What helps**

- One command, `blood check`, finds type, ownership, missing-error and missing-service mistakes in well under a second.
- Several errors come in one run. Syntax and name errors come first; type errors appear only once those are fixed.
- The compiler knows Rust habits. All of these were tried here:

| The model writes | The compiler answers |
|---|---|
| `let mut x` | "was removed; write `let` instead" |
| `x as i64` | "use `.to_i64()` instead" |
| `int` | "`int` is `i64` (or `u64` for a count)" |
| `use std::fs;` | "Blood has no `use`: write a name's full path where you use it" |
| `x: &str` | "Blood has no `&`: write `str`; a parameter is borrowed unless it says `mut` or `move`" |
| `println!("hi")` | "Blood has no macros: print with `std.sys.Stdio.write_out(...)?`" |
| `Some(1)` | "`Some(x)` is `.Some(x)`" |
| `impl Foo { }` | "`impl` is only for traits: write a method on its own, `fn Foo.name(p: Foo)`" |
| `s + "x"` | "`str` has no `+`: interpolate, `\"${a}${b}\"`" |
| `'abc'` | "a string takes double quotes" |
| an ignored failure | shows both the `?` form and the `catch` form, with the error names filled in |
| a file read without `needs` | shows the exact `needs { std.sys.Fs }` to add |

- Tests, fakes and property tests need no library.
- The permission system limits what a generated program can reach, if the harness writes the manifest.
- `std.sig` is a full machine-readable list of signatures to search or put in a prompt.

**What hurts**

- Models have little or no Blood in their training. `BLOOD.md` records that a 4B model wrote pseudo-code without help, and that with the guide and hints 0 of 31 Blood runs were really right, against 5 of 12 in Python with the same model.
- Blood looks like Rust and differs in the details a model writes by habit: no imports, no `&`, no `mut` on `let`, `.Some`, services, full names such as `std.sys.Stdio.eprintln`.
- Some hints are missing. `.to_ascii_lowercase()`, `.length()` and `.enumerate()` got only "no method", with no suggestion.
- Every function that touches the outside world must list services and errors. A change deep down spreads to all callers.
- `needs`, `fails`, `mut` and `move` are extra tokens and extra ways to fail.
- Examples on the web, and even older Blood code, may not compile: the syntax has changed in most releases.
- `$` in text must be doubled. A shell variable inside Blood text is read as a Blood name when this is forgotten.

**What `grammar` could add.** The package limits a model's output to a JSON Schema, regex or EBNF grammar, and can be used from C. No grammar of Blood itself in that format was found in the repository; there is a Tree-sitter grammar in `editors/`.

### 7.2 A harness like untildone, written in Blood
State on Linux x86-64. "Works" means a program here did it.

| Need | In Blood | State |
|---|---|---|
| HTTP client that streams SSE | `http.stream_request_sse` | works. Tokens arrived 300 ms apart, not in one block; a refused connection gave a clear error |
| Plain HTTP to a local address | `StreamConfig { allow_http: true, allow_private_ips: true }` | works. Both are off by default |
| Cancel and time limits for requests | `..._with_cancel` functions, `ClientTimeout` | exist in the signatures; not run |
| JSON | `std.json`, `@derive(std.Json)` | works |
| Run a command with a timeout | `std.sys.Process.run_status`, `timeout_ns` | works. Kills the whole group; loses partial output |
| Stream a command and kill its group | `std.sys.spawn_io` with `own_group: true`, `read_stdout_within`, `abort` | works; no process survived |
| Detach a background process | `SpawnOptions.detached`, `IoChild.detach` | exist; not run |
| Signals | `std.sys.Signals.open([.Int, .Term])`, `wait` | works for SIGTERM. Also Hup, Quit, Usr1, Usr2 |
| File locks, safe file replace | `std.sys.Fs.with_lock(path, .ExclusiveNonBlocking)`, `Fs.write_atomic` | works; a second lock was refused |
| Command line | `std.cli` | works |
| Terminal UI | `tui` | works on Linux; macOS stated; Windows not stated |
| Walk and watch folders | `walk`, `watch` | resolve and check; not run |
| Git | `git` reads only | commits need the `git` program as a child process |
| Local database | `bsqlite`, `sql.sqlite`, `kv` | resolve and check; not run |
| MCP | `mcp`, `mcp.stdio`: server only (early) | resolve and check; no client found |
| HTTPS to a hosted model | `http.tls` | exists; unaudited; not run |
| Many streams at once | `examples/llm-gateway` | works: 64 streams on 4 workers |
| Embed files in the program | No documented way. Compiler comments mention `@include_bytes`; 0.0.25 refused it (`not_built_yet`) | missing here |
| Single binary | Links to libc only | works for the build machine's platform and glibc version |
| Binaries for all platforms from one machine | Needs sysroots and SDKs, or one machine per platform | failed here. Go does this with two variables |
| Windows | Experimental | not verified |

**Other facts for a rewrite**

- Whoever builds the harness needs Clang. Users of a finished binary do not. Users whose harness writes Blood programs need both the compiler and Clang.
- Tests of a harness could use virtual time and in-memory files without extra libraries.
- The compiler can be pinned to one version in the manifest (`toolchain:`). Only the newest version gets fixes, including security fixes.
- The two decisions are independent. A Go harness can make a model write Blood; it only calls the `blood` program.

## 8. Not verified
- macOS, Windows, arm64, mobile and browsers; native windows and GPU drawing; speed against other languages.
- What most packages do at run time. Used here: `http`, `tui`, `terminal`, `ui` (build only), `regex`, `html`. The others only resolved and checked.
- HTTPS, WebSockets, HTTP/2, HTTP/3, databases, cryptography; the project's own test suites; `blood rewrite` and `blood update`.
- Release dates, number of contributors, outside users.
