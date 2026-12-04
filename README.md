# hcstudy: Highway Code study TUI

A terminal app for passing the UK car theory test. It's built on the two study
techniques with the strongest evidence behind them: **practice testing** and
**spaced repetition**.

```
go build -o hcstudy .
./hcstudy --exam 2027-01-31      # set your test date once; it's remembered
```

Flags: `--exam YYYY-MM-DD` (or `none`), `--new N` new questions per day (default 20),
`--data PATH` progress file (default `~/.local/share/hcstudy/progress.json`),
`--stats` prints a one-line summary.

## What's inside

| Screen | What it does |
|---|---|
| **Daily review** | Everything due today plus ~20 new questions, topics mixed. The main thing to do every day. |
| **Practise a topic** | 20-question rounds per DVSA topic (14 of them) or per Highway Code chapter. |
| **Mock theory test** | 50 questions, 57-minute timer, pass mark 43. No feedback until the end, flag & review like the real test. Mistakes go into your review queue. Each mock prefers questions you've met least often in earlier mocks, and only mocks from the last 30 days count towards the "ready to book" verdict. |
| **Weak spots** | The questions you've missed and haven't yet recovered (three correct reviews in a row, out to a week or more). |
| **Read / Search the Highway Code** | All 307 rules + H1–H3 + annexes, extracted from the PDF in `assets/`. MUST / MUST NOT are highlighted. Press `t` on a rule to be tested on it. |
| **Progress & readiness** | Coverage, accuracy per topic, mock history, streak, and a "ready to book?" verdict. |
| **Suspended questions** | Questions you hid with `x`; bring them back one at a time or all at once. |
| **How to study** | The method below, and memory hooks for the numbers that get examined. |

### Questions

* ~385 hand-written theory-test style questions across the 14 DVSA topics,
  each tied to the rule it tests and with an explanation (`internal/content/questions.json`).
* ~210 recall questions generated from the rule text itself
  (`internal/content/generate.go`), only from the chapters and annexes that
  matter to car drivers:
  * "Legal requirement or advice?": fill in MUST / MUST NOT / should / should not.
  * Numeric gap-fills (distances, speeds, times) with plausible distractors.

Options are shuffled every time, so you learn the answer, not its position.
Press `x` on any question to suspend it if it seems wrong or irrelevant;
undo it from **Suspended questions** in the menu.

## The study method (and why)

1. **Retrieval practice beats re-reading.** Every screen makes you answer
   before it shows you anything. Pulling an answer out of memory is what
   strengthens it.
2. **Spaced repetition** (SM-2, the Anki algorithm). Each question has its own
   schedule: right → the gap grows (1d, 3d, ~1 week, …); wrong → it comes back
   later in the same session, and again tomorrow. Answering a card again before
   it is due doesn't stretch its gap, so extra practice never hides a card you
   have only just learned. With `--exam` set, gaps are capped so everything is
   seen again before test day (a date that has passed is ignored).
3. **Interleaving.** Daily reviews mix topics, which helps you tell similar
   rules apart.
4. **Feedback + elaboration.** Every answer shows an explanation, and `r` opens
   the full rule. Knowing *why* makes a rule stick.
5. **Honest grading.** After a correct answer: `enter` = good, `h` = hard
   (guessed or hesitated), `e` = easy.
6. **Mock tests under test conditions,** weekly. Book when your last three
   are all 46+/50.

Daily: 20–30 min of Daily review. Weekly: one mock + Weak spots.
**Hazard perception** (the other half of the theory test, 44/75 to pass) needs
video clips, so practise it separately with the official DVSA material.

## Rebuilding the rule text

`internal/content/rules.json` is generated from a PDF of the Highway Code
(edition updated 10 April 2025). The 20 MB PDF is not tracked in git: put your
copy in `assets/` and run (needs poppler's `pdftotext`):

```
python3 tools/extract.py assets/the_official_highway_code_-_10-04-2025_3.pdf internal/content/rules.json
go test ./internal/content/
```

The extractor works from word positions and font sizes, because the PDF has no
real spaces around bold text and sets its tables in narrow columns. Tables
(speed limits, seat belts, penalties) become one line per row. The tests in
`internal/content/rules_test.go` fail if glued words, image captions or broken
table cells reappear.

Notes:

* The PDF doesn't include the sign images, so the sign questions describe
  signs in words. Study the official *Know your traffic signs* booklet alongside.
* The stopping-distance diagram is an image too; its figures are added to
  Rule 126 by `SUPPLEMENTS` in `tools/extract.py`.
