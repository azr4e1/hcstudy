package ui

import (
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

const guideText = `WHAT THE TEST IS
The car theory test has two parts, taken on the same day; you must pass both:
  • Multiple choice: 50 questions in 57 minutes. Pass mark 43/50 (86%).
  • Hazard perception: 14 video clips, 15 hazards, up to 5 points each.
    Pass mark 44/75. (This app doesn't cover it: use official DVSA clips.)
Questions come from 14 topic areas, all based on the Highway Code,
'Know your traffic signs' and the DVSA 'Essential skills' book.

WHY THIS APP WORKS THE WAY IT DOES
Learning research (e.g. Dunlosky et al., 2013, which rated 10 techniques) finds
two methods far ahead of the rest:

  1. Practice testing (retrieval practice). Pulling an answer out of memory
     strengthens it much more than re-reading or highlighting. So every
     screen here asks you something before showing you the answer.

  2. Spaced repetition (distributed practice). Reviewing just before you'd
     forget is the most efficient way to keep a fact. Each question has its
     own schedule: get it right and the gap grows (1 day, 3 days, about a
     week, ...). Get it wrong and it comes back today. Set your exam date
     (--exam) and gaps are capped so everything gets reviewed before the test.

Supporting techniques built in:
  • Interleaving: daily reviews mix topics. It feels harder, and it teaches
    you to tell similar rules apart (zebra vs pelican vs puffin...).
  • Immediate feedback + explanation: every answer shows why, and 'r' opens
    the actual rule. Understanding the reason is what makes a fact stick.
  • Honest self-grading: after a correct answer, press 'h' if you guessed or
    hesitated. Lucky guesses shouldn't be scheduled far away.
  • Full mock tests: practising under test conditions makes the real test
    feel familiar. Every mistake feeds your review queue.

THE PLAN
Daily (20–30 min, ideally at the same time each day):
  1. Daily review: clear everything due, plus ~20 new questions.
  2. If you miss something, press 'r' and read the rule it came from.
  3. Optional: read one Highway Code chapter, then press 'p' to test on it.

Weekly:
  • One full mock test, under real conditions (no notes, timer on).
  • Drill 'Weak spots' and any red topic in 'Progress'.

Book the test when your last three mocks are all 46+/50.
Day before: a light review only, then sleep. Sleep consolidates memory;
cramming late at night doesn't.

MEMORY HOOKS FOR THE NUMBERS THAT GET EXAMINED
  Stopping distances (feet): speed × 2, 2.5, 3, 3.5, 4, 4.5
    20mph 40ft · 30 75ft · 40 120ft · 50 175ft · 60 240ft · 70 315ft
  In metres: 12 · 23 · 36 · 53 · 73 · 96
  Thinking distance (m): 6, 9, 12, 15, 18, 21 (+3 per 10 mph)
  Gaps: 2 seconds dry → 4+ wet → up to 10× on ice
  Passing: cyclist 1.5 m (up to 30 mph) · horse 2 m at ≤10 mph · walker 2 m
  Parking: not within 10 m of a junction · warning triangle 45 m behind
  Headlights: when visibility < 100 m · horn banned 23:30–07:00 (built-up)
  Points: new drivers lose licence at 6 within 2 years · others 12 in 3 yrs
  Tyres: 1.6 mm across central ¾ · Eyesight: number plate at 20 m
  Signs: circles order, triangles warn, rectangles inform;
         red circle = don't, blue circle = do
  First aid: DR ABC · compressions 5–6 cm, 100/min · cool burns 20 min

MUST vs SHOULD
'MUST' / 'MUST NOT' in the Code = the law (criminal offence if broken).
'should' / 'do' = advice, but it can be used against you in court. The
"legal requirement or advice?" questions train exactly this distinction.

KEYS
Anywhere: q/esc back · ctrl+c quit. Answers: 1-4 or a-d.
After a correct answer: enter = good, h = hard, e = easy.
'x' suspends a question you think is broken or irrelevant.`

type guide struct {
	c  *ctx
	vp viewport.Model
}

func newGuide(c *ctx) *guide {
	g := &guide{c: c}
	g.layout()
	return g
}

func (g *guide) layout() {
	w := g.c.contentWidth()
	off := g.vp.YOffset
	g.vp = viewport.New(w, max(5, g.c.h-6))
	g.vp.SetContent(wrap(guideText, w))
	g.vp.SetYOffset(off)
}

func (g *guide) Init() tea.Cmd { return nil }

func (g *guide) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		g.layout()
		return g, nil
	case tea.KeyMsg:
		switch m.String() {
		case "q", "esc":
			return g, pop
		}
	}
	var cmd tea.Cmd
	g.vp, cmd = g.vp.Update(msg)
	return g, cmd
}

func (g *guide) View() string {
	w := g.c.contentWidth()
	return header("How to study", "", w) + "\n\n" + g.vp.View() + "\n\n" + help("↑↓/pgup/pgdn", "scroll", "q", "back")
}
