package actions

import "testing"

// A server that does not go on in the opened block sends a block of its own, mostly behind a sentence; and a short file can be closed
// and talked about. Either way the words became the file and the program was lost.
func TestWordsAroundTheFile(t *testing.T) {
	const python = "```python\n"
	for reply, want := range map[string]string{
		"Here is the file:\n\n```python\nprint(1)\n```\n":              "print(1)\n",
		"Sure!\nHere it is:\n```python\nprint(1)\n```\n\nIt prints 1.": "print(1)\n",
		"print(1)\n```\nRun it with:\n```bash\npython3 one.py\n```":    "print(1)\n",
		"Usage:\n```\nprint(1)\n":                                      "print(1)\n",
		"import sys\n\nprint(\"Here is the file:\")\n```\n":            "import sys\n\nprint(\"Here is the file:\")\n",
		"\"\"\"Tool.\n\nRun it like this:\n\"\"\"\nprint(1)\n```\n":    "\"\"\"Tool.\n\nRun it like this:\n\"\"\"\nprint(1)\n",
	} {
		if got, partial := Body(reply, false, python); got != want || partial {
			t.Errorf("%q\n got %q %v\nwant %q", reply, got, partial, want)
		}
	}
	const document = "This is a tool.\n\nRun it:\n```bash\npython3 one.py\n```\n"
	if got, _ := Body(document, false, "```markdown\n"); got != "This is a tool.\n\nRun it:\n```bash\npython3 one.py\n" && got != document {
		t.Errorf("the beginning of a document was lost: %q", got)
	}
}
