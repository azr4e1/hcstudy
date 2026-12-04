package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/azr4e1/hcstudy/internal/content"
	"github.com/azr4e1/hcstudy/internal/store"
)

var testNow = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

func newTestCtx(t *testing.T) *ctx {
	t.Helper()
	bank, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}
	prog, err := store.Load(filepath.Join(t.TempDir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &ctx{bank: bank, prog: prog, w: 80, h: 24, now: func() time.Time { return testNow }}
}

func key(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var enter = tea.KeyMsg{Type: tea.KeyEnter}

func curatedIDs(c *ctx, n int) []string {
	var ids []string
	for _, q := range c.bank.Curated() {
		if len(ids) == n {
			break
		}
		ids = append(ids, q.ID)
	}
	return ids
}

// answerKey returns the key that picks a right or wrong option for the
// quiz's current question.
func answerKey(z *quiz, right bool) tea.KeyMsg {
	for i, oi := range z.order {
		if (oi == z.q.Answer) == right {
			return key(string(rune('1' + i)))
		}
	}
	panic("no such option")
}

func TestQuizSuspendAfterWrongAnswerNeverReturns(t *testing.T) {
	c := newTestCtx(t)
	ids := curatedIDs(c, 8)
	z := newQuiz(c, "test", append([]string(nil), ids...))
	victim := z.q.ID

	z.Update(answerKey(z, false))
	if !z.answered || z.correct {
		t.Fatal("expected a wrong answer")
	}
	n := 0
	for _, id := range z.queue {
		if id == victim {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("wrong answer should be queued again: %d occurrences", n)
	}
	z.Update(key("x"))
	if !c.prog.Hide[victim] {
		t.Fatal("question not suspended")
	}
	for _, id := range z.queue[z.pos:] {
		if id == victim {
			t.Fatal("suspended question still queued")
		}
	}
	// progress is saved straight away
	saved, err := store.Load(c.prog.Path())
	if err != nil || !saved.Hide[victim] {
		t.Fatalf("suspension not saved (err %v)", err)
	}

	seen := 0
	for steps := 0; !z.finished; steps++ {
		if steps > 100 {
			t.Fatal("session did not finish")
		}
		if z.q.ID == victim {
			t.Fatal("suspended question came back")
		}
		seen++
		z.Update(answerKey(z, true))
		z.Update(enter)
	}
	if seen != len(ids)-1 {
		t.Fatalf("answered %d questions, want %d", seen, len(ids)-1)
	}
	for _, id := range z.missed {
		if id == victim {
			t.Fatal("suspended question offered for the missed drill")
		}
	}
	_ = z.View()
}

func TestQuizSuspendAfterSecondMiss(t *testing.T) {
	c := newTestCtx(t)
	z := newQuiz(c, "test", curatedIDs(c, 3))
	victim := z.q.ID
	z.Update(answerKey(z, false))
	z.Update(enter) // continue; it will come back
	suspendedIt := false
	for steps := 0; !z.finished; steps++ {
		if steps > 100 {
			t.Fatal("session did not finish")
		}
		if z.q.ID == victim {
			if suspendedIt {
				t.Fatal("suspended question came back")
			}
			z.Update(answerKey(z, false)) // queued a second time
			z.Update(key("x"))
			suspendedIt = true
			continue
		}
		z.Update(answerKey(z, true))
		z.Update(enter)
	}
	if !suspendedIt {
		t.Fatal("missed question never came back to be suspended")
	}
}

func TestQuizSkipsHiddenQuestions(t *testing.T) {
	c := newTestCtx(t)
	ids := curatedIDs(c, 3)
	c.prog.Hide[ids[0]] = true
	c.prog.Hide[ids[2]] = true
	z := newQuiz(c, "test", ids)
	if z.finished || z.q.ID != ids[1] {
		t.Fatalf("expected to start on the only visible question")
	}
	z.Update(answerKey(z, true))
	z.Update(enter)
	if !z.finished {
		t.Fatal("hidden question was loaded")
	}
}

func TestQuizCorrectAnswerAdvancesAndRecords(t *testing.T) {
	c := newTestCtx(t)
	ids := curatedIDs(c, 3)
	z := newQuiz(c, "test", ids)
	first := z.q.ID
	z.Update(answerKey(z, true))
	if !z.answered || !z.correct {
		t.Fatal("expected a correct answer")
	}
	if c.prog.Cards[first] != nil {
		t.Fatal("card recorded before grading")
	}
	z.Update(enter)
	card := c.prog.Cards[first]
	if card == nil || card.Seen != 1 || card.Correct != 1 || card.Reps != 1 || card.Interval != 1 {
		t.Fatalf("card after a Good answer: %+v", card)
	}
	if z.pos != 1 || z.q.ID != ids[1] || z.answered {
		t.Fatalf("did not advance: pos=%d q=%s answered=%v", z.pos, z.q.ID, z.answered)
	}
	if z.right != 1 || z.wrong != 0 {
		t.Fatalf("score %d/%d", z.right, z.wrong)
	}
}

func TestPickMock(t *testing.T) {
	c := newTestCtx(t)
	first := pickMock(c.bank, nil, mockQuestions)
	if len(first) != mockQuestions {
		t.Fatalf("got %d questions", len(first))
	}
	seen := map[string]int{}
	for _, q := range first {
		if q.Generated {
			t.Fatalf("%s is not a curated question", q.ID)
		}
		if seen[q.ID] > 0 {
			t.Fatalf("%s picked twice", q.ID)
		}
		seen[q.ID]++
	}

	// a second mock must prefer, topic by topic, the questions seen least
	for round := 0; round < 20; round++ {
		picked := map[string]bool{}
		maxPicked := map[string]int{}
		for _, q := range pickMock(c.bank, seen, mockQuestions) {
			if picked[q.ID] {
				t.Fatalf("%s picked twice", q.ID)
			}
			picked[q.ID] = true
			maxPicked[q.Topic] = max(maxPicked[q.Topic], seen[q.ID])
		}
		if len(picked) != mockQuestions {
			t.Fatalf("got %d distinct questions", len(picked))
		}
		for _, q := range c.bank.Curated() {
			if !picked[q.ID] && seen[q.ID] < maxPicked[q.Topic] {
				t.Fatalf("%s (in %d mocks) left out while a %q question seen in %d mocks was picked",
					q.ID, seen[q.ID], q.Topic, maxPicked[q.Topic])
			}
		}
	}
}

func TestMockResultCountsAppearances(t *testing.T) {
	c := newTestCtx(t)
	m := newMock(c)
	newMockResult(c, m)
	if len(c.prog.MockSeen) != mockQuestions || len(c.prog.Mocks) != 1 {
		t.Fatalf("MockSeen has %d ids, %d mocks recorded", len(c.prog.MockSeen), len(c.prog.Mocks))
	}
	for _, q := range m.qs {
		if c.prog.MockSeen[q.ID] != 1 {
			t.Fatalf("%s counted %d times", q.ID, c.prog.MockSeen[q.ID])
		}
	}
}

func longRule(c *ctx) *content.Rule {
	best := &c.bank.Rules[0]
	for i := range c.bank.Rules {
		if len(c.bank.Rules[i].Text) > len(best.Text) {
			best = &c.bank.Rules[i]
		}
	}
	return best
}

func shortRule(c *ctx) *content.Rule {
	best := &c.bank.Rules[0]
	for i := range c.bank.Rules {
		if len(c.bank.Rules[i].Text) < len(best.Text) {
			best = &c.bank.Rules[i]
		}
	}
	return best
}

func TestAppForwardsWindowSizeToWholeStack(t *testing.T) {
	c := newTestCtx(t)
	st := newStats(c)
	g := newGuide(c)
	rv := newRuleView(c, longRule(c))
	res := newMockResult(c, newMock(c))
	res.Update(key("w")) // open the mistakes review
	top := newTopics(c)
	a := &app{c: c, stack: []screen{newMenu(c), st, g, rv, res, top}}

	// scroll the screens underneath so we can check the position survives
	st.vp.SetYOffset(3)
	rv.vp.SetYOffset(2)

	a.Update(tea.WindowSizeMsg{Width: 120, Height: 50})
	if c.w != 120 || c.h != 50 {
		t.Fatalf("ctx size %dx%d", c.w, c.h)
	}
	check := func(name string, gotW, gotH, wantH int) {
		t.Helper()
		w := c.contentWidth()
		if gotW != w || gotH != wantH {
			t.Errorf("%s viewport %dx%d, want %dx%d", name, gotW, gotH, w, wantH)
		}
	}
	check("stats", st.vp.Width, st.vp.Height, 44)
	check("guide", g.vp.Width, g.vp.Height, 44)
	check("rule view", rv.vp.Width, rv.vp.Height, 41)
	check("mock review", res.vp.Width, res.vp.Height, 43)
	if st.vp.YOffset != 3 || rv.vp.YOffset != 2 {
		t.Errorf("scroll position lost on resize: stats %d, rule %d", st.vp.YOffset, rv.vp.YOffset)
	}
	if len(a.stack) != 6 || a.stack[1] != screen(st) || a.stack[5] != screen(top) {
		t.Error("stack changed by a resize")
	}

	a.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	check("stats (small)", st.vp.Width, st.vp.Height, 5)
	check("rule view (small)", rv.vp.Width, rv.vp.Height, 3)
	_ = a.View()
}

func TestWeakIDsExcludesRecoveredCards(t *testing.T) {
	c := newTestCtx(t)
	ids := curatedIDs(c, 5)
	c.prog.Cards[ids[0]] = &store.Card{Lapses: 2, Reps: 0, Interval: 0, Seen: 3, Correct: 1}   // weak
	c.prog.Cards[ids[1]] = &store.Card{Lapses: 1, Reps: 3, Interval: 3.6, Seen: 5, Correct: 4} // not yet
	c.prog.Cards[ids[2]] = &store.Card{Lapses: 3, Reps: 4, Interval: 12, Seen: 9, Correct: 6}  // recovered
	c.prog.Cards[ids[3]] = &store.Card{Reps: 1, Interval: 1, Seen: 1, Correct: 1}              // never lapsed
	c.prog.Cards[ids[4]] = &store.Card{Lapses: 1, Seen: 1}                                     // weak but suspended
	c.prog.Hide[ids[4]] = true

	got := map[string]bool{}
	for _, id := range c.weakIDs(100) {
		got[id] = true
	}
	if len(got) != 2 || !got[ids[0]] || !got[ids[1]] {
		t.Fatalf("weakIDs = %v", got)
	}
	m := newMenu(c)
	for _, it := range m.l.items {
		if it.data == actWeak && it.right != "2 questions" {
			t.Fatalf("menu weak count %q", it.right)
		}
	}
}

func TestRuleMarkedReadOnlyAtTheEnd(t *testing.T) {
	c := newTestCtx(t)
	c.h = 12

	// a long rule: opening it, or paging away from the top, is not reading it
	long := longRule(c)
	v := newRuleView(c, long)
	if v.vp.AtBottom() {
		t.Skip("longest rule fits on screen")
	}
	v.Update(tea.WindowSizeMsg{Width: 80, Height: 12})
	_ = v.View()
	if c.prog.ReadRules[long.ID] {
		t.Fatal("rule marked read on open")
	}
	v.Update(key("j"))
	v.Update(key("q"))
	if c.prog.ReadRules[long.ID] {
		t.Fatal("rule marked read without reaching the end")
	}
	for i := 0; i < 2000 && !v.vp.AtBottom(); i++ {
		v.Update(key("j"))
	}
	if !c.prog.ReadRules[long.ID] {
		t.Fatal("rule not marked read after scrolling to the end")
	}

	// paging through siblings with n/p does not mark the ones skipped over
	c.prog.ReadRules = map[string]bool{}
	other := shortRule(c)
	v = newRuleView(c, long)
	v.siblings, v.idx = []*content.Rule{long, other, long}, 0
	v.Update(key("n"))
	if c.prog.ReadRules[long.ID] || c.prog.ReadRules[other.ID] {
		t.Fatalf("paging marked rules read: %v", c.prog.ReadRules)
	}

	// a short rule that fits entirely is read once the user moves on
	c.h = 60
	c.prog.ReadRules = map[string]bool{}
	v = newRuleView(c, other)
	if !v.vp.AtBottom() {
		t.Skip("shortest rule does not fit on screen")
	}
	if c.prog.ReadRules[other.ID] {
		t.Fatal("short rule marked read on open")
	}
	v.Update(key("q"))
	if !c.prog.ReadRules[other.ID] {
		t.Fatal("short rule not marked read when leaving it")
	}
}

func TestSuspendedScreen(t *testing.T) {
	c := newTestCtx(t)
	ids := curatedIDs(c, 3)
	for _, id := range ids {
		c.prog.Hide[id] = true
	}
	c.prog.Hide["no-such-question"] = true

	if got := len(c.hiddenIDs()); got != 3 {
		t.Fatalf("hiddenIDs = %d, want 3 (stale id ignored)", got)
	}
	m := newMenu(c)
	found := false
	for _, it := range m.l.items {
		if it.data == actSuspended {
			found = true
			if it.right != "3 questions" {
				t.Fatalf("menu count %q", it.right)
			}
		}
	}
	if !found {
		t.Fatal("no menu entry for suspended questions")
	}
	if !strings.Contains(newStats(c).render(80), itoa(len(c.bank.Questions)-3)) {
		t.Error("stats total should subtract only hidden questions that exist")
	}

	s := newSuspended(c)
	if len(s.l.items) != 3 {
		t.Fatalf("%d items listed", len(s.l.items))
	}
	_ = s.View()
	s.Update(key("j"))
	second := s.l.items[1].data.(string)
	s.Update(key("u"))
	if c.prog.Hide[second] || len(s.l.items) != 2 {
		t.Fatalf("u did not unsuspend the selected question")
	}
	firstID := s.l.items[0].data.(string)
	s.Update(key("k"))
	s.Update(enter)
	if c.prog.Hide[firstID] || len(s.l.items) != 1 {
		t.Fatalf("enter did not unsuspend the selected question")
	}
	saved, err := store.Load(c.prog.Path())
	if err != nil || saved.Hide[firstID] || len(saved.Hide) != 2 {
		t.Fatalf("unsuspend not saved: %v %v", err, saved.Hide)
	}
	s.Update(key("U"))
	if len(c.prog.Hide) != 0 || len(s.l.items) != 0 {
		t.Fatalf("U left %v hidden", c.prog.Hide)
	}
	if !strings.Contains(s.View(), "No suspended questions") {
		t.Error("empty state not shown")
	}
	if _, cmd := s.Update(key("q")); cmd == nil {
		t.Error("q should go back")
	}
}

func TestExamCountdownAndPastDate(t *testing.T) {
	for d, want := range map[int]string{-3: "exam date passed", 0: "exam today", 1: "exam tomorrow", 2: "exam in 2 days", 30: "exam in 30 days"} {
		if got := examCountdown(d); got != want {
			t.Errorf("examCountdown(%d) = %q, want %q", d, got, want)
		}
	}
	c := newTestCtx(t)
	c.prog.ExamDate = "2026-12-01" // three days before testNow
	if v := newMenu(c).View(); !strings.Contains(v, "exam date passed") || strings.Contains(v, "exam in -") {
		t.Errorf("menu header for a past exam:\n%s", v)
	}
	if out := newStats(c).render(80); !strings.Contains(out, "3 days ago") || strings.Contains(out, "(-3 days)") {
		t.Error("stats exam line for a past exam")
	}
	c.prog.ExamDate = "2026-12-05"
	if v := newMenu(c).View(); !strings.Contains(v, "exam tomorrow") {
		t.Errorf("menu header for exam tomorrow:\n%s", v)
	}
}

func TestReadinessOnlyCountsRecentMocks(t *testing.T) {
	c := newTestCtx(t)
	s := newStats(c)
	mockAt := func(daysAgo, score int) store.MockResult {
		return store.MockResult{When: testNow.AddDate(0, 0, -daysAgo), Score: score, Total: 50}
	}
	c.prog.Mocks = []store.MockResult{mockAt(20, 48), mockAt(10, 47), mockAt(1, mockReady)}
	if got := s.readiness(200, 257); !strings.Contains(got, "Ready to book") {
		t.Errorf("three recent strong mocks: %q", got)
	}
	c.prog.Mocks = []store.MockResult{mockAt(45, 50), mockAt(10, 47), mockAt(1, 46)}
	if got := s.readiness(200, 257); strings.Contains(got, "Ready to book") {
		t.Errorf("a 45-day-old mock counted towards readiness: %q", got)
	}
	c.prog.Mocks = []store.MockResult{mockAt(90, 50), mockAt(80, 50), mockAt(70, 50)}
	if got := s.readiness(200, 257); strings.Contains(got, "Ready to book") || !strings.Contains(got, "No recent mock") {
		t.Errorf("only stale mocks: %q", got)
	}
	c.prog.Mocks = []store.MockResult{mockAt(3, 46), mockAt(2, 45), mockAt(1, 46)}
	if got := s.readiness(200, 257); !strings.Contains(got, "Nearly there") {
		t.Errorf("passing but under the margin: %q", got)
	}
}

func TestEveryScreenRendersWhenSmall(t *testing.T) {
	for _, size := range [][2]int{{40, 10}, {8, 3}, {0, 0}, {200, 60}} {
		c := newTestCtx(t)
		c.w, c.h = size[0], size[1]
		ids := curatedIDs(c, 6)
		c.prog.ExamDate = "2026-11-01"
		c.prog.Review(ids[0], store.Good, testNow.AddDate(0, 0, -2))
		c.prog.Review(ids[1], store.Again, testNow)
		c.prog.Hide[ids[5]] = true
		c.prog.Hide["gone"] = true

		answered := newQuiz(c, "Quiz", append([]string(nil), ids...))
		answered.Update(answerKey(answered, false))
		done := newQuiz(c, "Quiz", ids[:1])
		done.Update(answerKey(done, false))
		done.Update(enter)
		done.Update(answerKey(done, true))
		done.Update(enter)
		if !done.finished {
			t.Fatal("quiz should be finished")
		}
		m := newMock(c)
		m.Update(key("1"))
		m.Update(key("f"))
		confirm := newMock(c)
		confirm.Update(key("s"))
		res := newMockResult(c, m)
		review := newMockResult(c, newMock(c))
		review.Update(key("w"))
		rv := newRuleView(c, longRule(c))
		rv.siblings = []*content.Rule{longRule(c), shortRule(c)}
		srch := newSearch(c)
		srch.Update(key("fog"))

		screens := map[string]screen{
			"menu":           newMenu(c),
			"quiz":           newQuiz(c, "Quiz", append([]string(nil), ids...)),
			"quiz answered":  answered,
			"quiz finished":  done,
			"quiz empty":     newQuiz(c, "Quiz", nil),
			"topics":         newTopics(c),
			"chapters":       newChapters(c),
			"rule list":      newRuleList(c, "Search: fog", c.bank.Search("fog")),
			"rule list none": newRuleList(c, "Search: zzz", nil),
			"rule view":      rv,
			"search":         srch,
			"stats":          newStats(c),
			"guide":          newGuide(c),
			"mock intro":     newMockIntro(c),
			"mock":           m,
			"mock confirm":   confirm,
			"mock result":    res,
			"mock review":    review,
			"suspended":      newSuspended(c),
		}
		for name, s := range screens {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("%s panicked at %dx%d: %v", name, size[0], size[1], r)
					}
				}()
				if s.View() == "" {
					t.Errorf("%s rendered nothing at %dx%d", name, size[0], size[1])
				}
				// and again after a resize message and some navigation
				s, _ = s.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				for _, k := range []string{"j", "j", "k", "G", "g"} {
					s, _ = s.Update(key(k))
				}
				_ = s.View()
				_ = (&app{c: c, stack: []screen{s}}).View()
			}()
		}
	}
}

func TestRuleViewShowsChapterPosition(t *testing.T) {
	c := newTestCtx(t)
	r := c.bank.RuleByID["11"]
	if i, n := c.chapterPos(r); i != 11 || n != 35 {
		t.Fatalf("chapterPos(rule 11) = %d/%d, want 11/35", i, n)
	}
	out := newRuleView(c, r).View()
	if !strings.Contains(out, r.Chapter) || !strings.Contains(out, "11/35") {
		t.Fatalf("rule view lacks chapter name or position:\n%s", out)
	}
	// annexes count within their own chapter
	if i, n := c.chapterPos(c.bank.RuleByID["A7"]); i != 7 || n != 8 {
		t.Fatalf("chapterPos(A7) = %d/%d, want 7/8", i, n)
	}
}

func TestToggleRead(t *testing.T) {
	c := newTestCtx(t)
	key := func(r string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(r)} }
	r := c.bank.RuleByID["156"] // one line: fits on screen, so it is at the bottom at once
	v := newRuleView(c, r)
	v.Update(key("m"))
	if !c.prog.ReadRules[r.ID] {
		t.Fatal("m did not mark the rule read")
	}
	v.Update(key("m"))
	v.Update(key("j")) // any later key must not auto-mark it again
	if c.prog.ReadRules[r.ID] {
		t.Fatal("rule unmarked by hand was marked read again")
	}
	// from the rule list
	rl := newRuleList(c, r.Chapter, c.bank.RulesIn(r.Chapter))
	first := rl.rules[0]
	rl.Update(key("m"))
	if !c.prog.ReadRules[first.ID] || !strings.Contains(rl.View(), "✓") {
		t.Fatal("m in the rule list did not mark the selected rule")
	}
	rl.Update(key("m"))
	if c.prog.ReadRules[first.ID] {
		t.Fatal("second m in the rule list did not unmark it")
	}
}
