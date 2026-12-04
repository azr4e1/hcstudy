package ui

import (
	"fmt"
	"math/rand"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type menuAction int

const (
	actDaily menuAction = iota
	actTopic
	actMock
	actWeak
	actBrowse
	actSearch
	actStats
	actGuide
	actSuspended
	actQuit
)

type menu struct {
	c   *ctx
	l   list
	tip string
}

var tips = []string{
	"Test yourself before re-reading: retrieving an answer strengthens memory far more than reading it again.",
	"Little and often: 20–30 minutes a day beats a 4-hour cram the night before.",
	"Got one wrong? Press r to read the full rule. Connecting a fact to its reason makes it stick.",
	"Do a full mock test once a week. Aim for 46+/50 consistently before booking (the pass mark is 43).",
	"Mixed topics feel harder than one topic at a time, and that's why they work better.",
	"Stopping distances in feet: 20mph×2, 30×2.5, 40×3, 50×3.5, 60×4, 70×4.5.",
	"Thinking distance in metres goes up 3 per 10 mph: 6, 9, 12, 15, 18, 21.",
	"Circles give orders, triangles warn, rectangles inform.",
	"MUST / MUST NOT = the law. 'should' = advice. The theory test loves this distinction.",
	"Sleep consolidates memory: a short session before bed and a quick review in the morning works well.",
	"Explain a rule to yourself in your own words. If you can't, read it again.",
	"Don't forget hazard perception: it's half of the theory test and needs practice with video clips.",
}

func newMenu(c *ctx) *menu {
	m := &menu{c: c, tip: tips[rand.Intn(len(tips))]}
	m.refresh()
	return m
}

func (m *menu) refresh() {
	due := len(m.c.dueIDs())
	fresh := min(m.c.newAllowance(), len(m.c.newIDs(nil)))
	weak := len(m.c.weakIDs(len(m.c.prog.Cards)))
	hidden := len(m.c.hiddenIDs())
	sel := m.l.cursor
	m.l.items = []item{
		{title: "Daily review", right: fmt.Sprintf("%d due · %d new", due, fresh), data: actDaily},
		{title: "Practise a topic", right: "14 DVSA topics + chapters", data: actTopic},
		{title: "Mock theory test", right: "50 questions · 57 min", data: actMock},
		{title: "Weak spots", right: fmt.Sprintf("%d questions", weak), data: actWeak},
		{title: "Read the Highway Code", right: fmt.Sprintf("%d/%d read", len(m.c.prog.ReadRules), len(m.c.bank.Rules)), data: actBrowse},
		{title: "Search the Highway Code", right: "/", data: actSearch},
		{title: "Progress & readiness", data: actStats},
		{title: "How to study (method)", data: actGuide},
		{title: "Suspended questions", right: fmt.Sprintf("%d questions", hidden), data: actSuspended},
		{title: "Quit", data: actQuit},
	}
	m.l.cursor = sel
}

func (m *menu) Init() tea.Cmd { return nil }

func (m *menu) Update(msg tea.Msg) (screen, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	if m.l.update(k, 10) {
		return m, nil
	}
	switch k.String() {
	case "q", "esc":
		return m, pop
	case "/":
		return m, push(newSearch(m.c))
	case "d":
		return m.do(actDaily)
	case "t":
		return m.do(actTopic)
	case "m":
		return m.do(actMock)
	case "w":
		return m.do(actWeak)
	case "b":
		return m.do(actBrowse)
	case "s":
		return m.do(actStats)
	case "?":
		return m.do(actGuide)
	case "x":
		return m.do(actSuspended)
	case "enter", " ", "l", "right":
		if it, ok := m.l.selected(); ok {
			return m.do(it.data.(menuAction))
		}
	}
	return m, nil
}

func (m *menu) do(a menuAction) (screen, tea.Cmd) {
	switch a {
	case actDaily:
		return m, push(newQuiz(m.c, "Daily review", m.c.dailySession()))
	case actTopic:
		return m, push(newTopics(m.c))
	case actMock:
		return m, push(newMockIntro(m.c))
	case actWeak:
		return m, push(newQuiz(m.c, "Weak spots", m.c.weakIDs(25)))
	case actBrowse:
		return m, push(newChapters(m.c))
	case actSearch:
		return m, push(newSearch(m.c))
	case actStats:
		return m, push(newStats(m.c))
	case actGuide:
		return m, push(newGuide(m.c))
	case actSuspended:
		return m, push(newSuspended(m.c))
	case actQuit:
		return m, pop
	}
	return m, nil
}

// examCountdown words the days left until the exam for the menu header.
func examCountdown(days int) string {
	switch {
	case days < 0:
		return "exam date passed"
	case days == 0:
		return "exam today"
	case days == 1:
		return "exam tomorrow"
	}
	return fmt.Sprintf("exam in %d days", days)
}

func (m *menu) View() string {
	w := m.c.contentWidth()
	var b strings.Builder
	now := m.c.now()
	right := ""
	if s := m.c.prog.Streak(now); s > 0 {
		right = fmt.Sprintf("🔥 %d-day streak", s)
	}
	if d, ok := m.c.prog.DaysToExam(now); ok {
		if right != "" {
			right += " · "
		}
		right += examCountdown(d)
	}
	b.WriteString(header("Highway Code Study", right, w) + "\n")
	b.WriteString(subtleStyle.Render("UK car theory test prep · spaced repetition + practice testing") + "\n\n")
	b.WriteString(m.l.view(w, len(m.l.items)) + "\n\n")
	b.WriteString(boxStyle.Width(w-2).Render(subtleStyle.Render("Tip: ")+m.tip) + "\n\n")
	b.WriteString(help("↑↓/jk", "move", "enter", "open", "d t m w b s ? x", "shortcuts", "q", "quit"))
	return b.String()
}
