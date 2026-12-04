package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/azr4e1/hcstudy/internal/content"
	"github.com/azr4e1/hcstudy/internal/store"
)

type stats struct {
	c  *ctx
	vp viewport.Model
}

func newStats(c *ctx) *stats {
	s := &stats{c: c}
	s.refresh()
	return s
}

func (s *stats) refresh() {
	w := s.c.contentWidth()
	off := s.vp.YOffset
	s.vp = viewport.New(w, max(5, s.c.h-6))
	s.vp.SetContent(s.render(w))
	s.vp.SetYOffset(off)
}

func (s *stats) Init() tea.Cmd { return nil }

func (s *stats) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		s.refresh()
		return s, nil
	case tea.KeyMsg:
		switch m.String() {
		case "q", "esc", "enter":
			return s, pop
		}
	}
	var cmd tea.Cmd
	s.vp, cmd = s.vp.Update(msg)
	return s, cmd
}

func (s *stats) View() string {
	w := s.c.contentWidth()
	return header("Progress & readiness", "", w) + "\n\n" + s.vp.View() + "\n\n" + help("↑↓", "scroll", "q", "back")
}

func (s *stats) render(w int) string {
	c := s.c
	now := c.now()
	var b strings.Builder

	// ---- overview
	curated := c.bank.Curated()
	seenCur, matureCur := 0, 0
	for _, q := range curated {
		if card := c.prog.Cards[q.ID]; card != nil && card.Seen > 0 {
			seenCur++
			if card.Mature() {
				matureCur++
			}
		}
	}
	seenAll, matureAll, answers, correct := 0, 0, 0, 0
	for id, card := range c.prog.Cards {
		if !c.valid(id) {
			continue
		}
		seenAll++
		answers += card.Seen
		correct += card.Correct
		if card.Mature() {
			matureAll++
		}
	}
	total := len(c.bank.Questions) - len(c.hiddenIDs()) // stale hidden ids don't count

	b.WriteString(titleStyle.Render("Overview") + "\n")
	b.WriteString(fmt.Sprintf("Study streak       %s\n", plural(c.prog.Streak(now), "day")))
	b.WriteString(fmt.Sprintf("Due now            %d reviews\n", len(c.dueIDs())))
	b.WriteString(fmt.Sprintf("Answers given      %d (%s correct)\n", answers, strings.TrimSpace(pct(correct, answers))))
	b.WriteString(fmt.Sprintf("Rules read         %d / %d\n", len(c.prog.ReadRules), len(c.bank.Rules)))
	if d, ok := c.prog.DaysToExam(now); ok {
		var when string
		switch {
		case d < 0:
			when = fmt.Sprintf("%s ago; no longer limits review gaps. Set a new date with --exam", plural(-d, "day"))
		case d == 0:
			when = "today"
		case d == 1:
			when = "tomorrow"
		default:
			when = fmt.Sprintf("in %d days", d)
		}
		b.WriteString(wrap(fmt.Sprintf("Exam               %s (%s)", c.prog.ExamDate, when), w) + "\n")
	}
	b.WriteString("\n")
	bw := max(4, min(30, w-40))
	b.WriteString(fmt.Sprintf("Theory-test questions seen  %s %d/%d\n", bar(float64(seenCur)/float64(max(1, len(curated))), bw, cAccent), seenCur, len(curated)))
	b.WriteString(fmt.Sprintf("Theory-test questions known %s %d/%d\n", bar(float64(matureCur)/float64(max(1, len(curated))), bw, cGood), matureCur, len(curated)))
	b.WriteString(fmt.Sprintf("All questions seen          %s %d/%d\n", bar(float64(seenAll)/float64(max(1, total)), bw, cAccent), seenAll, total))
	b.WriteString(subtleStyle.Render("'Known' = remembered after a gap of 3+ weeks.") + "\n\n")

	// ---- readiness
	b.WriteString(titleStyle.Render("Readiness") + "\n")
	b.WriteString(wrap(s.readiness(seenCur, len(curated)), w) + "\n\n")

	// ---- topics
	b.WriteString(titleStyle.Render("By topic") + subtleStyle.Render("  (accuracy over all your answers)") + "\n")
	type row struct {
		name      string
		seen, tot int
		acc       float64
		accS      string
	}
	var rows []row
	for _, t := range content.Topics {
		t := t
		seen, tot, accS := c.topicStats(func(q *content.Question) bool { return q.Topic == t })
		r, a := 0, 0
		for i := range c.bank.Questions {
			q := &c.bank.Questions[i]
			if q.Topic == t {
				if card := c.prog.Cards[q.ID]; card != nil {
					r += card.Correct
					a += card.Seen
				}
			}
		}
		acc := -1.0
		if a > 0 {
			acc = float64(r) / float64(a)
		}
		rows = append(rows, row{t, seen, tot, acc, accS})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].acc < rows[j].acc })
	for _, r := range rows {
		col := cGood
		if r.acc < 0.86 {
			col = cWarn
		}
		if r.acc < 0.7 {
			col = cBad
		}
		accBar := subtleStyle.Render(strings.Repeat("░", 12))
		if r.acc >= 0 {
			accBar = bar(r.acc, 12, col)
		}
		b.WriteString(fmt.Sprintf("%-38s %s %s  %s\n", truncateTo(r.name, 38), accBar, r.accS,
			subtleStyle.Render(fmt.Sprintf("seen %d/%d", r.seen, r.tot))))
	}
	b.WriteString(subtleStyle.Render("86% ≈ the pass mark (43/50). Aim to get every topic green.") + "\n\n")

	// ---- mocks
	b.WriteString(titleStyle.Render("Mock tests") + "\n")
	if len(c.prog.Mocks) == 0 {
		b.WriteString("None yet. Take one once you've seen most questions, then about once a week.\n")
	}
	start := max(0, len(c.prog.Mocks)-10)
	for _, m := range c.prog.Mocks[start:] {
		res := goodStyle.Render("PASS")
		if m.Score < mockPass {
			res = badStyle.Render("FAIL")
		}
		b.WriteString(fmt.Sprintf("%s  %s %2d/%d  %s  %s\n", m.When.Format("Mon 02 Jan 15:04"),
			bar(float64(m.Score)/float64(m.Total), 20, cAccent), m.Score, m.Total, res,
			subtleStyle.Render((time.Duration(m.Seconds) * time.Second).String())))
	}
	b.WriteString("\n")

	// ---- activity (last 14 days)
	b.WriteString(titleStyle.Render("Last 14 days") + "\n")
	peak := 1
	for i := 0; i < 14; i++ {
		peak = max(peak, c.prog.Days[now.AddDate(0, 0, -i).Format("2006-01-02")])
	}
	for i := 13; i >= 0; i-- {
		d := now.AddDate(0, 0, -i)
		n := c.prog.Days[d.Format("2006-01-02")]
		b.WriteString(fmt.Sprintf("%s %s %d\n", d.Format("Mon 02"), bar(float64(n)/float64(peak), 20, cAccent), n))
	}
	b.WriteString("\n" + subtleStyle.Render("Progress file: "+c.prog.Path()))
	return b.String()
}

// readiness gives a plain-language verdict from mock scores and coverage.
func (s *stats) readiness(seen, total int) string {
	all := s.c.prog.Mocks
	now := s.c.now()
	// only recent mocks say anything about how ready you are today
	var mocks []store.MockResult
	for _, m := range all {
		if now.Sub(m.When) <= mockRecentDays*24*time.Hour {
			mocks = append(mocks, m)
		}
	}
	cover := float64(seen) / float64(max(1, total))
	if len(all) > 0 && len(mocks) == 0 {
		old := all[len(all)-1]
		return warnStyle.Render("No recent mock. ") + fmt.Sprintf("Your last mock test (%d/%d) was on %s, more than %d days ago, so it no longer counts. Take a fresh one to see where you are now.",
			old.Score, old.Total, old.When.Format("2 Jan 2006"), mockRecentDays)
	}
	if len(mocks) == 0 {
		if cover < 0.8 {
			return fmt.Sprintf("Keep going with daily reviews. You've seen %.0f%% of the theory-test questions. Start mock tests at around 80%%.", cover*100)
		}
		return "Good coverage. Take a mock test to measure where you are."
	}
	last := mocks[max(0, len(mocks)-3):]
	sum, passes := 0, 0
	for _, m := range last {
		sum += m.Score
		if m.Score >= mockReady {
			passes++
		}
	}
	avg := float64(sum) / float64(len(last))
	switch {
	case len(last) == 3 && passes == 3:
		return goodStyle.Render("Ready to book. ") + fmt.Sprintf("Your last 3 mocks (all within %d days) were all %d+/%d (average %.1f). Keep doing daily reviews until test day, and practise hazard perception clips too.", mockRecentDays, mockReady, mockQuestions, avg)
	case avg >= mockPass:
		return warnStyle.Render("Nearly there. ") + fmt.Sprintf("Recent mock average %.1f/%d. You're passing, but aim for %d+ three times in a row (within %d days) to have a safety margin on the day.", avg, mockQuestions, mockReady, mockRecentDays)
	default:
		return badStyle.Render("Not ready yet. ") + fmt.Sprintf("Recent mock average %.1f/%d (pass mark %d). Focus on your red topics and Weak spots, then retest in a few days.", avg, mockQuestions, mockPass)
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
