# Python or Blood

Which language should a small local model write its programs in? The short answer of the measurements: **Python, with Flint 1.1 as it is.**
Blood stays for those who ask for it, and for a model that is trained to write it (Akaeru). The numbers are from
[EXPERIMENTS.md](EXPERIMENTS.md); this page is the summary.

## The same 50 small apps in both languages

Flint 1.1, the same words, inputs, answers and limits (`bench/cases-stars`, one round is 50 apps):

| | Blood (one round) | Python (three rounds) |
|---|---|---|
| Works, by a hidden check | 28 of 50 | 47, 49 and 49 of 50 |
| Time for a round | 290 minutes | 22, 18 and 20 minutes |
| Median time of one app | 323 s | 20 s |
| Turns of the model for a round | 1,059 | 71, and 123 for two rounds |
| Said `SUCCESS` and was wrong | 5 | 3, 1 and 1 |

The hidden input of `27-downloads` could be read in two ways and was corrected afterwards. Its three Python programs pass it now, which
makes 48, 50 and 50, and leaves two false `SUCCESS` in 150 runs. In Blood one of the five (`26-build`) differs only by the last line end.
The version in Python had one more rule (`neither-again`) than the one in Blood.

With a model of 4B (FrogNano) it was the same: 0 of 31 finished Blood runs were really right, against 5 of 12 in Python.

## Why

The model knows Python from its training and does not know Blood. Of the 17 Blood apps that failed, 16 had been refused by the compiler for a
wrong type and 14 for an unknown name: it writes the functions of other languages. The program it has in mind is often right: with its own
Python program as an example it could write 9 of 19 failed apps in Blood. A longer guide in the prompt does not close the gap, and costs context.

## What each language gives

| | Python | Blood |
|---|---|---|
| The model knows it | yes | no; with training, not tried yet |
| Mistakes found before it runs | few by itself; untildone now reads the program and names what is not there (`missing-names`) | many: names, types, all at once, with the line |
| Handing over the program | needs Python on the machine; `zipapp` makes one file of it (tried by hand: 3 KB); PyInstaller makes a program without that need (not tried) | one program |
| Random inputs for tests | through a package; not used | in the language |
| Libraries | many, SQLite among them | few |
| What the model's mistakes look like | it runs, and may be wrong: more must be checked | it does not compile: honest, and slow |

## What Blood gave to Python

The work on Blood was not lost. Most rules of untildone do not depend on the language. Two came straight from it: the errors in the form of
a compiler (`missing-names`), and the error with its place and values (`hidden-error`), after `where-it-stopped` for Blood.

## When to choose Blood

- The person asks for it.
- The model has been trained on it. Whether that is enough is open: the plan is to train FrogNano and to measure it on the same apps.

Not known: how the two compare on programs of several files. Only Python was tried there.
