package ui

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/azr4e1/hcstudy/internal/content"
	"github.com/azr4e1/hcstudy/internal/store"
)

const (
	mockQuestions = 50
	mockPass      = 43
	// mockReady is the score to hit three times running before booking: the
	// pass mark plus a safety margin for nerves on the day.
	mockReady = 46
	// mockRecentDays is how long a mock result counts towards readiness.
	mockRecentDays = 30
	mockMinutes    = 57
)

// ---------------------------------------------------------------- intro

type mockIntro struct{ c *ctx }

func newMockIntro(c *ctx) *mockIntro { return &mockIntro{c} }

func (m *mockIntro) Init() tea.Cmd { return nil }

func (m *mockIntro) Update(msg tea.Msg) (screen, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "enter", " ":
			return m, replace(newMock(m.c))
		case "q", "esc":
			return m, pop
		}
	}
	return m, nil
}

func (m *mockIntro) View() string {
	w := m.c.contentWidth()
	text := fmt.Sprintf(`This mirrors the multiple-choice part of the DVSA car theory test:

  • %d questions drawn from all 14 topics
  • %d minutes on the clock
  • pass mark: %d/%d

You get no feedback until the end, just like the real test. You can move
between questions and flag ones to come back to. Any question you get wrong
goes straight into your review queue.

Take it somewhere quiet without notes. Treat it like the real thing.`, mockQuestions, mockMinutes, mockPass, mockQuestions)
	return header("Mock theory test", "", w) + "\n\n" + wrap(text, w) + "\n\n" + help("enter", "start", "q", "back")
}

// ---------------------------------------------------------------- test

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

type mock struct {
	c       *ctx
	qs      []*content.Question
	orders  [][]int
	answers []int // chosen display index, -1 = none
	flags   []bool
	cur     int
	cursor  int
	start   time.Time
	end     time.Time
	confirm bool // asking "submit?"
	quitAsk bool
}

// pickMock draws questions spread evenly across topics, like the real test.
// Within a topic it prefers the questions that have appeared in the fewest
// mocks so far (seen: question id -> count), so repeat mocks measure knowledge
// rather than memory of the previous mock; ties are broken at random.
func pickMock(b *content.Bank, seen map[string]int, n int) []*content.Question {
	byTopic := map[string][]*content.Question{}
	for _, q := range b.Curated() {
		byTopic[q.Topic] = append(byTopic[q.Topic], q)
	}
	topics := append([]string(nil), content.Topics...)
	rand.Shuffle(len(topics), func(i, j int) { topics[i], topics[j] = topics[j], topics[i] })
	for _, t := range topics {
		qs := byTopic[t]
		rand.Shuffle(len(qs), func(i, j int) { qs[i], qs[j] = qs[j], qs[i] })
		sort.SliceStable(qs, func(i, j int) bool { return seen[qs[i].ID] < seen[qs[j].ID] })
	}
	var out []*content.Question
	for len(out) < n {
		added := false
		for _, t := range topics {
			if len(out) == n {
				break
			}
			if len(byTopic[t]) > 0 {
				out = append(out, byTopic[t][0])
				byTopic[t] = byTopic[t][1:]
				added = true
			}
		}
		if !added {
			break
		}
	}
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func newMock(c *ctx) *mock {
	qs := pickMock(c.bank, c.prog.MockSeen, mockQuestions)
	m := &mock{c: c, qs: qs, start: c.now()}
	m.end = m.start.Add(mockMinutes * time.Minute)
	for _, q := range qs {
		m.orders = append(m.orders, rand.Perm(len(q.Options)))
		m.answers = append(m.answers, -1)
		m.flags = append(m.flags, false)
	}
	return m
}

func (m *mock) Init() tea.Cmd { return tick() }

func (m *mock) remaining() time.Duration {
	return m.end.Sub(m.c.now())
}

func (m *mock) goTo(i int) {
	if i < 0 || i >= len(m.qs) {
		return
	}
	m.cur = i
	m.cursor = max(0, m.answers[i])
}

func (m *mock) finish() (screen, tea.Cmd) {
	return m, replace(newMockResult(m.c, m))
}

func (m *mock) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch k := msg.(type) {
	case tickMsg:
		if m.remaining() <= 0 {
			return m.finish()
		}
		return m, tick()
	case tea.KeyMsg:
		s := k.String()
		if m.confirm {
			m.confirm = false
			if s == "y" || s == "enter" {
				return m.finish()
			}
			return m, nil
		}
		if m.quitAsk {
			m.quitAsk = false
			if s == "y" {
				return m, pop
			}
			return m, nil
		}
		switch s {
		case "esc", "q":
			m.quitAsk = true
		case "1", "a":
			m.pick(0)
		case "2", "b":
			m.pick(1)
		case "3", "c":
			m.pick(2)
		case "4", "d":
			m.pick(3)
		case "up", "k":
			m.cursor = (m.cursor + 3) % 4
		case "down", "j":
			m.cursor = (m.cursor + 1) % 4
		case "enter", " ":
			m.pick(m.cursor)
		case "right", "l", "n", "tab":
			m.goTo(m.cur + 1)
		case "left", "h", "p", "shift+tab":
			m.goTo(m.cur - 1)
		case "f":
			m.flags[m.cur] = !m.flags[m.cur]
		case "u": // jump to next unanswered or flagged
			for i := 1; i <= len(m.qs); i++ {
				j := (m.cur + i) % len(m.qs)
				if m.answers[j] < 0 || m.flags[j] {
					m.goTo(j)
					break
				}
			}
		case "s":
			m.confirm = true
		}
	}
	return m, nil
}

func (m *mock) pick(i int) {
	m.answers[m.cur] = i
	m.cursor = i
	if m.cur+1 < len(m.qs) {
		m.goTo(m.cur + 1)
	}
}

func (m *mock) answeredCount() (n, flagged int) {
	for i, a := range m.answers {
		if a >= 0 {
			n++
		}
		if m.flags[i] {
			flagged++
		}
	}
	return
}

func (m *mock) View() string {
	w := m.c.contentWidth()
	rem := m.remaining()
	if rem < 0 {
		rem = 0
	}
	clock := fmt.Sprintf("⏱ %02d:%02d", int(rem.Minutes()), int(rem.Seconds())%60)
	if rem < 5*time.Minute {
		clock = badStyle.Render(clock)
	}
	n, flagged := m.answeredCount()
	var b strings.Builder
	b.WriteString(header(fmt.Sprintf("Mock test · question %d of %d", m.cur+1, len(m.qs)),
		fmt.Sprintf("answered %d · flagged %d  ", n, flagged)+clock, w) + "\n")
	b.WriteString(m.strip(w) + "\n\n")

	q := m.qs[m.cur]
	if m.flags[m.cur] {
		b.WriteString(warnStyle.Render("⚑ flagged") + "\n")
	}
	b.WriteString(textStyle.Bold(true).Width(w).Render(q.Q) + "\n\n")
	letters := "ABCD"
	for i, oi := range m.orders[m.cur] {
		label := fmt.Sprintf("%c  %s", letters[i], q.Options[oi])
		mark, st := "  ", textStyle
		if m.answers[m.cur] == i {
			mark, st = goodStyle.Render("● "), selStyle
		} else if m.cursor == i {
			mark, st = selStyle.Render("▸ "), selStyle
		}
		b.WriteString(mark + st.Width(w-2).Render(label) + "\n")
	}
	b.WriteString("\n")
	switch {
	case m.confirm:
		msg := "Submit your test now?"
		if n < len(m.qs) {
			msg = fmt.Sprintf("You have %d unanswered. Submit anyway?", len(m.qs)-n)
		}
		b.WriteString(warnStyle.Render(msg+" (y/n)") + "\n")
	case m.quitAsk:
		b.WriteString(warnStyle.Render("Abandon this test? Nothing will be recorded. (y/n)") + "\n")
	default:
		b.WriteString(help("1-4", "answer", "←→", "prev/next", "f", "flag", "u", "next unanswered/flagged", "s", "submit", "q", "abandon"))
	}
	return b.String()
}

// strip shows one cell per question: answered, flagged, current.
func (m *mock) strip(w int) string {
	var b strings.Builder
	for i := range m.qs {
		ch := "·"
		st := subtleStyle
		if m.answers[i] >= 0 {
			ch, st = "■", textStyle
		}
		if m.flags[i] {
			ch, st = "⚑", warnStyle
		}
		if i == m.cur {
			st = selStyle
			if ch == "·" {
				ch = "□"
			}
		}
		b.WriteString(st.Render(ch))
	}
	return b.String()
}

// ---------------------------------------------------------------- results

type mockResult struct {
	c      *ctx
	m      *mock
	score  int
	topics map[string][2]int
	vp     viewport.Model
	review bool
}

func newMockResult(c *ctx, m *mock) *mockResult {
	r := &mockResult{c: c, m: m, topics: map[string][2]int{}}
	now := c.now()
	if c.prog.MockSeen == nil {
		c.prog.MockSeen = map[string]int{}
	}
	for i, q := range m.qs {
		c.prog.MockSeen[q.ID]++
		t := r.topics[q.Topic]
		t[1]++
		ok := m.answers[i] >= 0 && m.orders[i][m.answers[i]] == q.Answer
		if ok {
			r.score++
			t[0]++
		} else {
			c.prog.Lapse(q.ID, now) // straight into the review queue
		}
		r.topics[q.Topic] = t
	}
	secs := int(now.Sub(m.start).Seconds())
	c.prog.Mocks = append(c.prog.Mocks, store.MockResult{When: now, Score: r.score, Total: len(m.qs), Seconds: secs, ByTopic: r.topics})
	c.save()
	return r
}

func (r *mockResult) Init() tea.Cmd { return nil }

func (r *mockResult) Update(msg tea.Msg) (screen, tea.Cmd) {
	if _, ok := msg.(tea.WindowSizeMsg); ok {
		if r.review {
			r.buildReview()
		}
		return r, nil
	}
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "q", "esc":
			if r.review {
				r.review = false
				return r, nil
			}
			return r, pop
		case "w":
			if !r.review {
				r.review = true
				r.vp = viewport.Model{} // start from the top
				r.buildReview()
				return r, nil
			}
		case "enter":
			if !r.review {
				return r, pop
			}
		}
	}
	if r.review {
		var cmd tea.Cmd
		r.vp, cmd = r.vp.Update(msg)
		return r, cmd
	}
	return r, nil
}

func (r *mockResult) buildReview() {
	w := r.c.contentWidth()
	var b strings.Builder
	letters := "ABCD"
	n := 0
	for i, q := range r.m.qs {
		a := r.m.answers[i]
		if a >= 0 && r.m.orders[i][a] == q.Answer {
			continue
		}
		n++
		b.WriteString(textStyle.Bold(true).Width(w).Render(fmt.Sprintf("%d. %s", i+1, q.Q)) + "\n")
		yours := "(no answer)"
		if a >= 0 {
			yours = fmt.Sprintf("%c  %s", letters[a], q.Options[r.m.orders[i][a]])
		}
		b.WriteString(badStyle.Render("✗ You: ") + wrap(yours, w-8) + "\n")
		b.WriteString(goodStyle.Render("✓ Answer: ") + wrap(q.Options[q.Answer], w-11) + "\n")
		b.WriteString(subtleStyle.Width(w).Render(q.Explain) + "\n\n")
	}
	if n == 0 {
		b.WriteString("Nothing to review: full marks!")
	}
	off := r.vp.YOffset // keep the scroll position when rebuilding on resize
	r.vp = viewport.New(w, max(5, r.c.h-7))
	r.vp.SetContent(b.String())
	r.vp.SetYOffset(off)
}

func (r *mockResult) View() string {
	w := r.c.contentWidth()
	if r.review {
		return header("Mock test · mistakes", "", w) + "\n\n" + r.vp.View() + "\n\n" + help("↑↓", "scroll", "q", "back to results")
	}
	var b strings.Builder
	total := len(r.m.qs)
	verdict := goodStyle.Render("PASS")
	if r.score < mockPass {
		verdict = badStyle.Render("FAIL")
	}
	b.WriteString(header("Mock test result", "", w) + "\n\n")
	b.WriteString(fmt.Sprintf("Score: %d / %d   %s   (pass mark %d)\n", r.score, total, verdict, mockPass))
	col := cGood
	if r.score < mockPass {
		col = cBad
	}
	b.WriteString(bar(float64(r.score)/float64(total), min(50, w), col) + "\n")
	used := time.Duration(int(r.c.now().Sub(r.m.start).Seconds())) * time.Second
	b.WriteString(subtleStyle.Render(fmt.Sprintf("Time used: %s of %d:00", used, mockMinutes)) + "\n\n")

	b.WriteString(titleStyle.Render("By topic") + "\n")
	var names []string
	for t := range r.topics {
		names = append(names, t)
	}
	sort.Slice(names, func(i, j int) bool {
		a, c := r.topics[names[i]], r.topics[names[j]]
		return float64(a[0])/float64(a[1]) < float64(c[0])/float64(c[1])
	})
	for _, t := range names {
		v := r.topics[t]
		col := cGood
		if v[0] < v[1] {
			col = cWarn
		}
		if float64(v[0])/float64(v[1]) < 0.6 {
			col = cBad
		}
		b.WriteString(fmt.Sprintf("%-38s %s %d/%d\n", truncateTo(t, 38), bar(float64(v[0])/float64(v[1]), 12, col), v[0], v[1]))
	}
	b.WriteString("\n")
	if r.score < total {
		b.WriteString(subtleStyle.Render("Your mistakes have been added to today's review queue.") + "\n\n")
	}
	b.WriteString(help("w", "review mistakes", "enter", "done"))
	return b.String()
}

func truncateTo(s string, n int) string {
	if len([]rune(s)) <= n {
		return s
	}
	return truncate(s, n)
}
