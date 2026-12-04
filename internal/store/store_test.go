package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestScheduling(t *testing.T) {
	p, err := Load(filepath.Join(t.TempDir(), "p.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	c := p.Review("a", Good, now)
	if c.Interval != 1 || !c.Due.Equal(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("first good: %+v", c)
	}
	c = p.Review("a", Good, now.AddDate(0, 0, 1))
	if c.Interval != 3 {
		t.Fatalf("second good interval %v", c.Interval)
	}
	c = p.Review("a", Good, now.AddDate(0, 0, 4))
	if c.Interval != 7.5 {
		t.Fatalf("third good interval %v", c.Interval)
	}
	c = p.Review("a", Again, now.AddDate(0, 0, 12))
	if c.Reps != 0 || c.Lapses != 1 || c.Ease >= 2.5 || c.Due.After(now.AddDate(0, 0, 12)) {
		t.Fatalf("again: %+v", c)
	}
	if got := p.DueIDs(now.AddDate(0, 0, 12), func(string) bool { return true }); len(got) != 1 {
		t.Fatalf("due after lapse: %v", got)
	}
}

func TestExamCap(t *testing.T) {
	p, _ := Load(filepath.Join(t.TempDir(), "p.json"))
	p.ExamDate = "2026-12-11"
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	c := p.Review("a", Easy, now)
	c = p.Review("a", Easy, now)
	c = p.Review("a", Easy, now)
	if c.Interval > 5 {
		t.Fatalf("interval %v not capped to half the days left", c.Interval)
	}
}

func TestSaveLoadAndStreak(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "p.json")
	p, _ := Load(path)
	now := time.Now()
	p.Review("a", Good, now.AddDate(0, 0, -1))
	p.Review("b", Good, now)
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	q, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Cards) != 2 || q.Streak(now) != 2 || q.NewToday(now) != 1 {
		t.Fatalf("cards=%d streak=%d newToday=%d", len(q.Cards), q.Streak(now), q.NewToday(now))
	}
}

func newProg(t *testing.T) *Progress {
	t.Helper()
	p, err := Load(filepath.Join(t.TempDir(), "p.json"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSameDayRepeatsDoNotInflate(t *testing.T) {
	p := newProg(t)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	first := *p.Review("a", Good, now)
	var c *Card
	for i := 1; i <= 4; i++ {
		c = p.Review("a", Good, now.Add(time.Duration(i)*time.Minute))
	}
	if c.Interval != first.Interval || c.Ease != first.Ease || c.Reps != first.Reps || !c.Due.Equal(first.Due) {
		t.Fatalf("same-day repeats changed the schedule: first %+v, now %+v", first, *c)
	}
	if c.Seen != 5 || c.Correct != 5 || p.Days[Day(now)] != 5 {
		t.Fatalf("answers not counted: seen=%d correct=%d days=%d", c.Seen, c.Correct, p.Days[Day(now)])
	}
	// Easy and Hard must not move it either
	p.Review("a", Easy, now.Add(time.Hour))
	c = p.Review("a", Hard, now.Add(2*time.Hour))
	if c.Interval != 1 || c.Ease != 2.5 || c.Reps != 1 {
		t.Fatalf("same-day easy/hard changed the schedule: %+v", *c)
	}
	// a wrong answer still resets it, and the relearning answer counts
	c = p.Review("a", Again, now.Add(3*time.Hour))
	if c.Reps != 0 || c.Lapses != 1 || c.Interval != 0 {
		t.Fatalf("again: %+v", *c)
	}
	c = p.Review("a", Good, now.Add(4*time.Hour))
	if c.Reps != 1 || c.Interval != 1 {
		t.Fatalf("relearn after lapse: %+v", *c)
	}
}

func TestEarlyReviewScalesGrowth(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	setup := func() *Progress {
		p := newProg(t)
		p.Cards["a"] = &Card{Reps: 3, Interval: 10, Ease: 2.5, Seen: 3, Correct: 3,
			Last: now, Due: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)}
		return p
	}
	// on time: full growth 10 -> 25
	if c := setup().Review("a", Good, now.AddDate(0, 0, 10)); c.Interval != 25 {
		t.Fatalf("on-time interval %v, want 25", c.Interval)
	}
	// 5 of 10 days elapsed: half the growth, 10 + 15*0.5
	p := setup()
	at := now.AddDate(0, 0, 5)
	c := p.Review("a", Good, at)
	if c.Interval != 17.5 || c.Reps != 4 {
		t.Fatalf("half-way interval %v reps %d, want 17.5 and 4", c.Interval, c.Reps)
	}
	if want := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 18); !c.Due.Equal(want) {
		t.Fatalf("due %v, want %v", c.Due, want)
	}
	// 1 of 10 days: a tenth of the growth, and never below the old interval
	if c := setup().Review("a", Good, now.AddDate(0, 0, 1)); c.Interval != 11.5 {
		t.Fatalf("one-day interval %v, want 11.5", c.Interval)
	}
	if c := setup().Review("a", Hard, now.AddDate(0, 0, 1)); c.Interval < 10 || c.Interval > 12 {
		t.Fatalf("early hard interval %v", c.Interval)
	}
}

func TestPastExamDateIgnored(t *testing.T) {
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	review := func(exam string) float64 {
		p := newProg(t)
		p.ExamDate = exam
		p.Cards["a"] = &Card{Reps: 3, Interval: 10, Ease: 2.5, Seen: 3, Correct: 3,
			Last: now.AddDate(0, 0, -10), Due: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)}
		return p.Review("a", Good, now).Interval
	}
	if got := review("2026-12-01"); got != 25 {
		t.Fatalf("past exam date: interval %v, want 25 (uncapped)", got)
	}
	if got := review("2026-12-09"); got != 25 {
		t.Fatalf("exam yesterday: interval %v, want 25 (uncapped)", got)
	}
	if got := review("2026-12-10"); got != 1 {
		t.Fatalf("exam today: interval %v, want 1", got)
	}
	if got := review("2026-12-11"); got != 1 {
		t.Fatalf("exam tomorrow: interval %v, want 1", got)
	}
	if got := review("2026-12-30"); got != 10 {
		t.Fatalf("exam in 20 days: interval %v, want 10", got)
	}
	p := newProg(t)
	p.ExamDate = "2026-12-01"
	if d, ok := p.DaysToExam(now); !ok || d != -9 {
		t.Fatalf("DaysToExam = %d, %v", d, ok)
	}
}

func TestCardWeak(t *testing.T) {
	cases := []struct {
		c    Card
		want bool
	}{
		{Card{}, false},
		{Card{Reps: 5, Interval: 30}, false},
		{Card{Lapses: 1}, true},
		{Card{Lapses: 2, Reps: 2, Interval: 9}, true},
		{Card{Lapses: 2, Reps: 3, Interval: 6}, true},
		{Card{Lapses: 2, Reps: 3, Interval: 7}, false},
		{Card{Lapses: 4, Reps: 6, Interval: 40}, false},
	}
	for _, tc := range cases {
		if got := tc.c.Weak(); got != tc.want {
			t.Errorf("%+v Weak() = %v, want %v", tc.c, got, tc.want)
		}
	}
}

func TestMockSeenRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.json")
	p, _ := Load(path)
	if p.MockSeen == nil {
		t.Fatal("MockSeen not initialised")
	}
	p.MockSeen["q1"] = 2
	p.MockSeen["q2"]++
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	q, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.MockSeen) != 2 || q.MockSeen["q1"] != 2 || q.MockSeen["q2"] != 1 {
		t.Fatalf("MockSeen = %v", q.MockSeen)
	}
}

func TestDueSurvivesDST(t *testing.T) {
	loc, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Skip(err)
	}
	p := newProg(t)
	p.Cards["a"] = &Card{Reps: 1, Interval: 1, Ease: 2.5, Seen: 1, Correct: 1,
		Last: time.Date(2027, 3, 26, 10, 0, 0, 0, loc), Due: time.Date(2027, 3, 27, 0, 0, 0, 0, loc)}
	// clocks go forward on 28 March 2027; 3 days later must still be midnight
	c := p.Review("a", Good, time.Date(2027, 3, 27, 10, 0, 0, 0, loc))
	if want := time.Date(2027, 3, 30, 0, 0, 0, 0, loc); !c.Due.Equal(want) {
		t.Fatalf("due %v, want %v", c.Due, want)
	}
}
