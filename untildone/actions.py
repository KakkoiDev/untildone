"""What the model may do in a turn, and turning whatever it wrote into exactly one valid action.

The schema is sent to the server, which constrains sampling to it: a turn cannot be prose, a plan or a broken call.
`parse` is the second line of defence, for servers that ignore the schema and for replies cut off half way.
"""
import json
import re

TOOLS = {
    "run": ("command", "run a shell command in the workspace"),
    "read_file": ("path", "read a file"),
    "write_file": ("path content", "create or replace a whole file"),
    "edit_file": ("path old new", "replace the exact text `old` (must occur once) with `new`"),
    "append_file": ("path content", "add text to the end of a file"),
    "note": ("text", "remember one fact for later; notes survive when old messages are dropped"),
    "done": ("", "say the step is finished; the check decides"),
}
WRITES = {"write_file", "edit_file", "append_file"}
ALIASES = {"bash": "run", "shell": "run", "sh": "run", "execute": "run", "exec": "run", "run_command": "run",
           "terminal": "run", "execute_bash": "run", "read": "read_file", "cat": "read_file", "open": "read_file",
           "view": "read_file", "view_file": "read_file", "write": "write_file", "create": "write_file",
           "create_file": "write_file", "save_file": "write_file", "edit": "edit_file", "replace": "edit_file",
           "str_replace": "edit_file", "append": "append_file", "remember": "note", "finish": "done",
           "complete": "done", "stop": "done", "submit": "done"}
FIELDS = {"cmd": "command", "code": "content", "file": "path", "file_path": "path", "filename": "path",
          "filepath": "path", "text": "content", "contents": "content", "old_string": "old", "new_string": "new",
          "old_str": "old", "new_str": "new", "oldText": "old", "newText": "new", "note": "text", "script": "command"}


def schema(allowed=None):
    """One object per tool. `allowed` narrows it: a tool left out cannot be sampled this turn."""
    options = []
    for tool, (args, _) in TOOLS.items():
        if allowed is not None and tool not in allowed:
            continue
        props = {"thought": {"type": "string", "maxLength": 240}, "tool": {"const": tool}}
        for arg in args.split():
            props[arg] = {"type": "string"} if arg != "path" else {"type": "string", "minLength": 1, "maxLength": 200}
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
        if name in want and name not in out:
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
        if action["tool"] not in ("write_file", "append_file"):
            return None, f"the {action['tool']} call was cut off before it was complete"
        lines = action["content"].splitlines(keepends=True)
        if len(lines) < 4:
            return None, "the file content was cut off almost immediately"
        action["content"], action["partial"] = "".join(lines[:-1]), True
    # A small model sometimes escapes twice, so the whole file arrives as one line holding literal \n.
    body = action.get("content", "")
    if "\n" not in body and body.count("\\n") >= 2:
        action["content"] = body.replace("\\n", "\n").replace("\\t", "\t").replace('\\"', '"')
    return action, None
