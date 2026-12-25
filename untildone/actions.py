"""What the model may do in a turn, and turning whatever it wrote into exactly one valid action.

The schema is sent to the server, which constrains sampling to it: a turn cannot be prose, a plan or a broken call.
File content is never part of the JSON: a small model forgets to escape a quote, the quote ends the string, and the file
is silently cut there. The action names the file; the content follows as plain text in a second reply (`body`).
`parse` is the second line of defence, for servers that ignore the schema and for replies cut off half way.
"""
import json
import re
import warnings

TOOLS = {
    "run": ("command", "run a shell command in the current folder"),
    "read_file": ("path", "read a file"),
    "write_file": ("path", "create a file, or replace the whole file"),
    "edit_lines": ("path first last", "replace lines first..last of a long file (last = first - 1 inserts)"),
    "append_file": ("path", "add text to the end of a file"),
    "delete": ("path", "remove a file or folder"),
    "note": ("text", "remember one fact for later; notes survive when old messages are dropped"),
    "done": ("", "say the step is finished; the check decides"),
}
WRITES = {"write_file", "edit_lines", "append_file"}      # the content comes in a second reply
NUMBERS = {"first", "last", "from_line"}
ALIASES = {"bash": "run", "shell": "run", "sh": "run", "execute": "run", "exec": "run", "run_command": "run",
           "terminal": "run", "execute_bash": "run", "read": "read_file", "cat": "read_file", "open": "read_file",
           "view": "read_file", "view_file": "read_file", "write": "write_file", "create": "write_file",
           "create_file": "write_file", "save_file": "write_file", "edit": "write_file", "edit_file": "write_file",
           "remove": "delete", "rm": "delete", "delete_file": "delete", "remove_file": "delete", "replace_lines": "edit_lines", "append": "append_file", "remember": "note", "finish": "done",
           "complete": "done", "stop": "done", "submit": "done"}
FIELDS = {"cmd": "command", "code": "content", "file": "path", "file_path": "path", "filename": "path",
          "filepath": "path", "text": "content", "contents": "content", "start": "first", "end": "last", "note": "text", "script": "command"}


def schema(allowed=None, thought=240, long_files=False, paths=None, gone=""):
    """One object per tool. `allowed` narrows it: a tool left out cannot be sampled this turn. `thought`: room to reason.
    `paths`: the only files a write may name. `gone`: the only one that may be deleted."""
    options = []
    for tool, (args, _) in TOOLS.items():
        if allowed is not None and tool not in allowed:
            continue
        props = {"thought": {"type": "string", "maxLength": thought}, "tool": {"const": tool}}
        for arg in args.split():
            props[arg] = {"type": "integer"} if arg in NUMBERS else {"type": "string"} if arg != "path" else {"type": "string", "minLength": 1, "maxLength": 200}
        if paths and tool in WRITES:
            props["path"] = {"type": "string", "enum": paths}
        if gone and tool == "delete":
            props["path"] = {"type": "string", "enum": [gone]}
        if tool == "read_file" and long_files:
            props["from_line"] = {"type": "integer"}
        options.append({"type": "object", "properties": props, "required": list(props), "additionalProperties": False})
    return {"anyOf": options}


def _strings(text):
    """(open_quote, escaped) at the end of text, and the stack of open brackets."""
    stack, quote, escaped = [], False, False
    for ch in text:
        if quote:
            if escaped:
                escaped = False
            elif ch == "\\":
                escaped = True
            elif ch == '"':
                quote = False
        elif ch == '"':
            quote = True
        elif ch in "{[":
            stack.append("}" if ch == "{" else "]")
        elif ch in "}]" and stack:
            stack.pop()
            if not stack:
                break
    return quote, escaped, stack


def _first_object(text):
    at = text.find("{")
    while at >= 0:
        try:
            value, _ = json.JSONDecoder(strict=False).raw_decode(text[at:])
            if isinstance(value, dict):
                return value
        except ValueError:
            pass
        at = text.find("{", at + 1)
    return None


def _close(text):
    """A reply cut mid-object: close the open string and brackets so what arrived can be used."""
    at = text.find("{")
    if at < 0:
        return None
    text = text[at:]
    quote, escaped, stack = _strings(text)
    if not stack:
        return None
    text = re.sub(r"\\u[0-9a-fA-F]{0,3}$", "", text) if quote else text.rstrip().rstrip(",:")
    if quote and escaped and text.endswith("\\"):
        text = text[:-1]
    for tail in (('"' if quote else "") + "".join(reversed(stack)), '":""' + "".join(reversed(stack))):
        try:
            value = json.loads(text + tail, strict=False)
            return value if isinstance(value, dict) else None
        except ValueError:
            continue
    return None


def _normal(value):
    """Accept the usual shapes: {tool, ...}, {name, arguments}, {action: {...}}, {function: {...}}."""
    for key in ("action", "function", "tool_call"):
        if isinstance(value.get(key), dict):
            value = {**{k: v for k, v in value.items() if k == "thought"}, **value[key]}
    tool = value.get("tool") or value.get("name") or value.get("tool_name") or value.get("action") or value.get("function")
    args = value.get("arguments", value.get("args", value.get("parameters", value.get("input"))))
    if isinstance(args, str):
        try:
            args = json.loads(args, strict=False)
        except ValueError:
            args = None
    flat = {**value, **(args if isinstance(args, dict) else {})}
    if not isinstance(tool, str):
        return None
    tool = tool.strip().lower()
    tool = ALIASES.get(tool, tool)
    if tool not in TOOLS:
        return None
    want = TOOLS[tool][0].split()
    out = {"tool": tool, "thought": str(flat.get("thought", ""))[:400]}
    for key, val in flat.items():
        name = key if key in want else FIELDS.get(key, key)
        if tool == "note" and key in ("content", "text", "fact"):
            name = "text"
        if (name in want or name == "from_line" or (name == "content" and tool in WRITES)) and name not in out:
            out[name] = val if isinstance(val, str) else json.dumps(val)
    return out


def parse(text, cut=False):
    """(action, None) or (None, what was wrong). `action['partial']` marks content that was cut off."""
    text = re.sub(r"<think>.*?(</think>|$)", "", text or "", flags=re.S).strip()
    if not text:
        return None, "the reply was empty"
    value, partial = _first_object(text), False
    action = _normal(value) if value else None
    if action is None:
        value = _close(text)
        action, partial = (_normal(value) if value else None), True
    if action is None:
        fence = re.search(r"```(?:bash|sh|shell)\s*\n(.*?)```", text, re.S)
        if fence and fence.group(1).strip():
            return {"tool": "run", "thought": "", "command": fence.group(1).strip()}, None
        return None, "the reply was not an action"
    missing = [a for a in TOOLS[action["tool"]][0].split() if a not in action]
    if missing:
        return None, f"{action['tool']} needs {', '.join(missing)}"
    if partial:
        if action["tool"] not in ("write_file", "append_file") or "content" not in action:
            return None, f"the {action['tool']} call was cut off before it was complete"
        lines = action["content"].splitlines(keepends=True)
        if len(lines) < 4:
            return None, "the file content was cut off almost immediately"
        action["content"], action["partial"] = "".join(lines[:-1]), True
    if "content" in action:
        action["content"] = unescaped(action["path"], action["content"])
    return action, None


def unescaped(path, text):
    """Content that arrived escaped twice (one line full of literal \\n) gets its line breaks back.

    For Python the compiler decides, so a legitimate "\\n" inside a string is never touched.
    """
    if "\\n" not in text:
        return text
    fixed = text.replace("\\n", "\n").replace("\\t", "\t").replace('\\"', '"')
    if path.endswith(".py"):
        return fixed if not compiles(text) and compiles(fixed) else text
    return fixed if "\n" not in text.strip("\n") and text.count("\\n") >= 2 else text


def compiles(text):
    try:
        with warnings.catch_warnings():
            warnings.simplefilter("ignore")
            compile(text, "x", "exec")
        return True
    except (SyntaxError, ValueError):
        return False


LANGUAGE = {"py": "python", "js": "javascript", "ts": "typescript", "sh": "bash", "md": "markdown", "yml": "yaml", "htm": "html", "txt": "text"}


def opening(path):
    """The code block the model's reply is started with, so the only way to go on is the file itself."""
    kind = path.rsplit(".", 1)[-1].lower() if "." in path.rsplit("/", 1)[-1] else "text"
    return f"```{LANGUAGE.get(kind, kind)}\n"


def body(text, cut=False, started=""):
    """(content, partial) from the second reply: what is inside the outermost code block, else the whole text.

    `started` is the opening we wrote for the model. A server that ignores it returns a whole block of its own.
    """
    text = re.sub(r"<think>.*?(</think>|$)", "", text or "", flags=re.S).strip("\n")
    if started and not re.match(r"[^\n]{0,80}\n?[ \t]*```\w*\n", text):
        text = started + text
    value = _first_object(text)
    if value and (TOOLS.keys() & {str(value.get("tool")), str(value.get("name"))}
                  or "thought" in value and value.keys() <= {"thought", "tool", "path", "command", "content", "name"}):
        return "", False                      # another action instead of the file: never save that as the file
    fences = list(re.finditer(r"^[ \t]*(`{3,}|~{3,})[^\n]*$", text, re.M))
    if fences:
        start = fences[0].end() + 1
        closed = len(fences) > 1
        # a file may hold code blocks of its own (markdown): the last fence is the end only when the count is even
        content = text[start:fences[-1].start()] if closed and (len(fences) % 2 == 0 or not cut) else text[start:]
        cut = cut and not (closed and len(fences) % 2 == 0)
    else:
        content = text
    if cut:
        content = "".join(content.splitlines(keepends=True)[:-1])
    if content and not content.endswith("\n"):
        content += "\n"
    return content, cut
