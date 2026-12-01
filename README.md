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
| **Mock theory test** | 50 questions, 57-minute timer, pass mark 43. No feedback until the end, flag & review like the real test. Mistakes go into your review queue. |
| **Weak spots** | The questions you've missed most. |
| **Read / Search the Highway Code** | All 307 rules + H1–H3 + annexes, extracted from the PDF in `assets/`. MUST / MUST NOT are highlighted. Press `t` on a rule to be tested on it. |
| **Progress & readiness** | Coverage, accuracy per topic, mock history, streak, and a "ready to book?" verdict. |
| **How to study** | The method below, and memory hooks for the numbers that get examined. |

### Questions

* ~257 hand-written theory-test style questions across the 14 DVSA topics,
  each tied to the rule it tests and with an explanation (`internal/content/questions.json`).
* ~265 recall questions generated from the rule text itself:
  * "Legal requirement or advice?": fill in MUST / MUST NOT / should / should not.
  * Numeric gap-fills (distances, speeds, times) with plausible distractors.

Options are shuffled every time, so you learn the answer, not its position.
Press `x` on any question to suspend it if it seems wrong or irrelevant.

## The study method (and why)

1. **Retrieval practice beats re-reading.** Every screen makes you answer
   before it shows you anything. Pulling an answer out of memory is what
   strengthens it.
2. **Spaced repetition** (SM-2, the Anki algorithm). Each question has its own
   schedule: right → the gap grows (1d, 3d, ~1 week, …); wrong → it comes back
   later in the same session, and again tomorrow. With `--exam` set, gaps are
   capped so everything is seen again before test day.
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

`internal/content/rules.json` is generated from the PDF (needs poppler's `pdftotext`):

```
python3 tools/extract.py assets/the_official_highway_code_-_10-04-2025_3.pdf internal/content/rules.json
```

Note: the PDF doesn't include the sign images, so the sign questions describe
signs in words. Study the official *Know your traffic signs* booklet alongside.
