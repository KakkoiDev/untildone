# What the guide does not make obvious (compiler 0.0.25, each point seen while writing these 40 programs)

Numbers
- A number needs a type at its `let` when nothing on the same line gives one: `let i = 0; while i < 3` → `untyped_literal … annotate the binding`. Write `let i: u64 = 0`. Same for `7.to_f64()` (write `7u64.to_f64()`), `${10.0 / 3.0}` (`10.0f64`) and `let c = 'a'` (`let c: u8 = 'a'`).
- Types never mix by themselves: `let c: i64 = a` → `expected i64, found u64: convert it with .to_i64()`.
- A `u64` below zero stops the program (`blood trap: integer_overflow`, not catchable): compare before subtracting. `a.checked_add(b)?`, `_sub`, `_mul` fail with `std.Overflow` instead; `checked_div` names `std.DivByZero` as well.
- An `f64` prints as `4.0` or `3.3333333333333335`; for a fixed number of decimals count in tenths or cents (temperatures, change).
- `std.num.parse_u64` accepts `+5`, refuses blanks around the number: `.trim()` first.
Failures
- parse_* names two failures. `?` alone in `main` → `std.Overflow is not handled here` unless both are in `fails { … }`; `catch` must name both or end with `_ => ?` (pass on) or `_ => { … }`: `this catch does not cover every case of std.Overflow`.
- `let r = try parse_x(s)` with two failures → `try wraps exactly one failure into a Result<T, E>`. Works: `let r: Option<u64> = try parse_x(s)`, then `let .Some(n) = r else { … return 1 }` or `if r is .Some(n) { … }`.
- `return 1` and `break` are allowed inside a `catch` arm, so `let n = try { … ? } catch { … return 1 }` gives `n` its value directly.
- An own failure is a plain `struct BadLine { number: u64 }`, `fail BadLine { number: 3 }`, `fails { BadLine }`, and in `catch` `BadLine { number } => …`.
- `v.pop()` fails with `std.NotFound`: `v.pop() ?? 0`, or `v.try_pop()` for an `Option`. An index out of range stops the program (`trap: bounds_check`).
Text
- No `+`: `str has no +: interpolate, or append`. `s.push(97)` or `s.push(v.len())` → `expected str, found u64`: write `s.push("${v.len()}")`.
- `s[0]` → `str does not support [] indexing`; use `s.byte(i)` (compare with `'a'`), `s[a..b]`, `s.chars()`.
- `for c in s.chars()` gives `std.text.Char`, not `u32`: a list of them is `[c for c in s.chars()]` or `Vec<std.text.Char>`; append with `out.push_char(c)`; after arithmetic it is a `u32`: `out.push_scalar(c)`. It cannot be a Map key (`no impl of std.Eq for std.text.Char`): use `std.text.from_scalar(c)`, a `str`.
- `.len()` counts bytes; count characters with a loop over `.chars()`.
- `lines()` drops a last line end and the `\r` of Windows lines; `split_whitespace()` is the way to words (`split(" ")` gives empty parts).
- Join is `std.text.join(parts, ", ")`; `", ".join(parts)` → `no method .join on str`. `s.upper()`, `s.repeat(n)`, `s.count(x)`, `s.split_once("=")?` (fields `.before`, `.after`) exist.
- `{` and `}` in a text need no escape; `$$` is a dollar; `\{` → `unknown literal escape`.
Ownership
- `let w = v[0]` and `let out = s` are views: changing `v` afterwards → `cannot mutate or move v while view w borrows it`: write `v[0].clone()`.
- `v.push(word)` of a borrowed text → needs `word.clone()` (`move word` only for a value you own): `the callee keeps this argument` (seen as `convention_mismatch`).
- `m.for_each { k, v => rows.push(…) }` may change a local of the function around it; a Map has no order of keys to print: copy to a `Vec` of structs and `sort_by { a, b => a.key.cmp(b.key) }`.
Other
- `for i, x in v` → `a for binds one pattern`: use `for i in 0..v.len()`. `a++`, `? :`, `let mut`, `println` are refused with the replacement in the message.
- A helper that reads or prints says so: `fn read_input(…) -> str needs { std.sys.Fs, std.sys.Stdio } fails { … }`; `main` itself uses `provide { std.sys.Host }`.
- An uncaught failure in `main` ends with exit code 1 and `blood failure: std.Malformed`; a refused program also ends with 1, so a test must look at standard error too.
