package actions

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
)

// closer closes what one line of a Python file left open, and asks the compiler whether the file can then be read: a bracket
// ("'(' was never closed"), a quote ("unterminated string literal"), the colon of def, if and for, or a closing bracket too
// many. A line that goes on in the next one (it ends with a comma, a bracket or an operator) is left alone. All or nothing:
// the answer is "no" unless the whole file compiles in the end.
const closer = `import sys, json, re
PAIRS = {"(": ")", "[": "]", "{": "}"}
OLD = sys.version_info < (3, 10)  # the Python of a Mac: it names no reason, and for an open bracket the line where it noticed
BLOCK = re.compile(r"\s*(async|class|def|elif|else|except|finally|for|if|try|while|with)\b")
def error(text):
    try:
        compile(text, "x", "exec")
    except SyntaxError as e:
        return e
    except BaseException:
        return False
def left_open(line):
    stack, quote, i = [], "", 0
    while i < len(line):
        c = line[i]
        if quote:
            if c == "\\":
                i += 1
            elif c == quote:
                quote = ""
        elif c in "'\"":
            quote = c
        elif c == "#":
            break
        elif c in PAIRS:
            stack.append(PAIRS[c])
        elif stack and c == stack[-1]:
            stack.pop()
        i += 1
    return "".join(reversed(stack)), quote
def candidates(line, e):
    message, bare = e.msg or "", line.rstrip()
    closers, quote = left_open(line)
    if quote:
        if "triple" not in message:
            yield bare + quote + left_open(bare + quote)[0]
            yield bare + quote
    elif closers:  # the compiler does not always say "was never closed": "invalid syntax" and "forgot a comma?" are said of it too
        if not re.search(r"[,(\[{+\-*/%=\\]$", bare):
            if bare.endswith(":"):
                yield bare[:-1] + closers + ":"
            yield bare + closers
    elif message.startswith("expected ':'") or OLD and message == "invalid syntax" and BLOCK.match(line) and not bare.endswith(":"):
        yield bare + ":"
    elif message.startswith("unmatched"):
        at = (e.offset or 0) - 1
        if 0 <= at < len(line) and line[at] in ")]}":
            yield line[:at] + line[at + 1:]
lines, notes = sys.stdin.buffer.read().decode("utf-8", "replace").split("\n"), []
for _ in range(8):
    e = error("\n".join(lines))
    if not e:
        break
    n = (e.lineno or 0) - 1
    if not 0 <= n < len(lines):
        break
    before = next((m for m in range(n - 1, -1, -1) if lines[m].strip()), -1) if OLD else -1
    for at, new in [(n, new) for new in candidates(lines[n], e)] + [(before, new) for new in candidates(lines[before], e) if before >= 0 and left_open(lines[before])[0]]:
        then = error("\n".join(lines[:at] + [new] + lines[at + 1:]))
        if then is None or then and ((then.lineno or 0) > n + 1 or OLD and "EOF" in then.msg and "EOF" not in e.msg):
            notes.append("line %d: %s" % (at + 1, new.strip()))
            lines[at] = new
            break
    else:
        break
print(json.dumps({"text": "\n".join(lines), "lines": notes}) if notes and error("\n".join(lines)) is None else "no")`

// Closed is the Python file with what a line left open closed: a bracket, a quote, the colon after def. The second result says
// which lines, as they are now; it is empty when the text is as it was. The compiler decides: the text changes only if it could
// not be read before and can be read after.
//
// An 8B model wrote `print('\t'.join(v.ljust(w) for v in row)` six times in a row, each time with one bracket missing at the
// end, and said each time that a bracket was missing. Small models do not count brackets; a program does.
func Closed(path, text string) (string, []string) {
	if !strings.HasSuffix(path, ".py") || strings.TrimSpace(text) == "" || Compiles(text) {
		return text, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), compileTime)
	defer cancel()
	command := exec.CommandContext(ctx, "python3", "-I", "-S", "-W", "ignore", "-c", closer)
	command.Stdin = strings.NewReader(text)
	command.WaitDelay = compileTime
	out, _ := command.Output()
	var answer struct {
		Text  string   `json:"text"`
		Lines []string `json:"lines"`
	}
	if json.Unmarshal(out, &answer) != nil || len(answer.Lines) == 0 {
		return text, nil
	}
	return answer.Text, answer.Lines
}
