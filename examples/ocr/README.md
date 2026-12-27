# Example: an OCR app, built by an 8B model

`TASK.md` is a plan of ten small steps, each with a check. `samples/` are the pictures and texts the checks use.
`built-by-lfm2.5-8b/` is what LFM2.5 8B (4-bit, on 4 CPU cores) made of it with untildone. No line in it was written or
corrected by a person. It did not come from one run: steps 1 to 4 are from an earlier run with an older untildone, where the
model was stuck several times; what stopped it there was repaired in untildone (see docs/GUARDRAILS.md), and the run went on.

    cd examples/ocr                     # needs: tesseract, python3 with Pillow and pytest
    untildone run TASK.md --url http://127.0.0.1:8080/v1

## What came out

| | |
|---|---|
| Steps done, each by its check | 10 of 10 |
| Time, with the untildone of today | steps 5 to 9: 37 minutes; step 10: 2 minutes. Steps 1 to 4 took over an hour in the earlier run |
| Behaviour checks the model never saw (one picture, a folder, .jpg, .tif, a missing file, a file that is no picture) | 7 of 7 |
| 44 pictures it never saw: pages read exactly right | 29 (plain Tesseract: 26) |
| The same 44: characters right | 81.8% (plain Tesseract: 89.7%) |

Read the last two lines together. The app cleans every picture before reading it. That repairs pictures that are faint, grainy or
white on dark, and it harms large real scans. The plan asks to compare both ways with `score` and keep the better one; the app does
not, and no check of the plan notices. Two of the four tests the model wrote test nothing (their loops run over an empty folder).
A check proves what it checks, and nothing more.

## What the plan teaches

The first plan had one step for "a folder of pictures". The model was stuck on it for hours. Split into two steps (a function
that reads a folder, then the last lines of the program that call it), it took four minutes. For a small model the size of a step
is where the ability comes from: one thing per step, said as plainly as a recipe, with a check of its own.

Step 10 was added after the first run: the hidden checks found that a `.jpg` in a folder was written over with its own text.
Finished steps were recognised as passing in seconds, and only the new step was worked on.
