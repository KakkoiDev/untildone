#!/usr/bin/env python3
"""Tests of the training-data scripts, on a small made-up Blood repository. Run: python3 train/test_prepare.py"""
import json, os, subprocess, sys, tempfile, unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import bloodsrc, prepare, repairs

LIB = '''/// Text helpers.
namespace std;

/// The words of `s`, split at spaces. An empty text gives no words.
pub fn std.text.words(s: str) -> Vec<str> {
    let out: Vec<str> = []
    if s.len == 0 { return out } // nothing: "}" in a comment
    out
}

fn hidden(a: u64) -> u64 { a }
'''
TESTS = '''test "words of an empty text" {
    let w: Vec<str> = std.text.words("")
    assert w.len() == 0u64
}
'''
MAIN = '''/// Prints its input again.
pub fn main() -> u8 fails { std.sys.IoError } {
    provide { std.sys.Host } {
        let text: str = std.sys.Stdio.read_all()?
        std.sys.Stdio.print(text)
        0
    }
}
'''


def tree(root, files):
    for path, text in files.items():
        os.makedirs(os.path.dirname(os.path.join(root, path)), exist_ok=True)
        with open(os.path.join(root, path), 'w') as f:
            f.write(text)


class Reading(unittest.TestCase):
    def test_a_function_with_its_doc_and_its_whole_body(self):
        found = list(bloodsrc.functions(LIB))
        self.assertEqual([f[0] for f in found], ['std.text.words', 'hidden'])
        name, signature, doc, whole = found[0]
        self.assertEqual(signature, 'pub fn std.text.words(s: str) -> Vec<str>')
        self.assertTrue(doc.startswith('The words of `s`'))
        self.assertTrue(whole.rstrip().endswith('}') and 'out\n}' in whole, whole)

    def test_a_test_block_with_its_name(self):
        self.assertEqual([(n, t.count('\n')) for n, t in bloodsrc.tests(TESTS)], [('words of an empty text', 3)])

    def test_files_near_the_bench_tasks_are_left_out(self):
        with tempfile.TemporaryDirectory() as root:
            tree(root, {'std/text/words.blood': LIB, 'examples/roman/main.blood': MAIN, 'pkg/md2html/a.blood': MAIN, 'apps/cat/main.blood': MAIN})
            self.assertEqual(bloodsrc.files(root), ['std/text/words.blood', 'apps/cat/main.blood'])


class Spoiling(unittest.TestCase):
    def change(self, kind, line):
        find, put = next((f, p) for k, f, p in repairs.KINDS + [('quotes', None, None)] if k == kind)
        return repairs.spoil(line, kind, find, put)

    def test_the_habits_of_rust(self):
        for kind, line, want in [
            ('let_mut', '    let n = 1', '    let mut n = 1'),
            ('colons', '    x = std.num.parse_u64(s)?', '    x = std::num::parse_u64(s)?'),
            ('quotes', '    out.push("abc") // "x"', '    out.push(\'abc\') // "x"'),
            ('cast', '    let n = v.len().to_u64()', '    let n = v.len() as u64'),
            ('fails_gone', 'pub fn main() -> u8 fails { std.sys.IoError } {', 'pub fn main() -> u8 {'),
            ('no_question', '    let t = read(a)?', '    let t = read(a)'),
        ]:
            self.assertEqual(self.change(kind, line), want, kind)

    def test_what_a_string_holds_stays(self):
        self.assertIsNone(self.change('colons', '    out.push("std.num.parse_u64(s)")'))
        self.assertEqual(self.change('push_str', '    out.push("${a} let b")'), '    out.push_str("${a} let b")')


class Preparing(unittest.TestCase):
    def test_the_same_input_gives_the_same_set_and_every_line_is_a_chat(self):
        with tempfile.TemporaryDirectory() as root:
            blood, programs = os.path.join(root, 'blood'), os.path.join(root, 'programs')
            tree(blood, {'std/text/words.blood': LIB, 'std/text/words_tests.blood': TESTS, 'apps/cat/main.blood': MAIN, 'examples/roman/main.blood': MAIN})
            tree(programs, {'echo/echo.blood': MAIN, 'echo/task.txt': 'Write echo.blood: it prints its input.\n\nA program echo.blood that repeats standard input.\n'})
            raw = os.path.join(root, 'repairs.jsonl')
            with open(raw, 'w') as f:
                f.write(json.dumps({'kind': 'let_mut', 'path': 'apps/cat/main.blood', 'file': 'main.blood', 'line': 4, 'first': 1,
                                    'shown': MAIN.split('\n')[:7], 'says': '[load] rejected old_syntax: `let mut` was removed', 'right': MAIN.split('\n')[3]}) + '\n')
            texts = []
            for out in ('a', 'b'):
                subprocess.run([sys.executable, os.path.join(HERE, 'prepare.py'), '--blood', blood, '--programs', programs, '--repairs', raw,
                                '--out', os.path.join(root, out)], check=True, capture_output=True)
                texts.append(bloodsrc.read(os.path.join(root, out, 'train.jsonl')) + bloodsrc.read(os.path.join(root, out, 'valid.jsonl')))
            self.assertEqual(texts[0], texts[1])
            chats = [json.loads(l)['messages'] for l in texts[0].splitlines()]
            self.assertTrue(chats)
            for m in chats:
                self.assertEqual([x['role'] for x in m], ['system', 'user', 'assistant'])
                self.assertTrue(m[2]['content'].startswith('```blood\n') or m[0]['content'] == prepare.KNOWS, m)
            said = '\n'.join(m[1]['content'] for m in chats)
            self.assertNotIn('roman', said)
            self.assertIn('Write `echo.blood`.', said)
            self.assertIn('4 |         let text: str = std.sys.Stdio.read_all()?', said)  # the refused line, numbered as the harness shows it
            self.assertIn('In Blood, in the standard library: what does `std.text.words` do', said)
            self.assertIn('Write the Blood test "words of an empty text"', said)
            self.assertEqual(sum(m[1]['content'].endswith('Write `echo.blood`.') for m in chats), 6)  # two ways to ask, three times each


if __name__ == '__main__':
    unittest.main()
