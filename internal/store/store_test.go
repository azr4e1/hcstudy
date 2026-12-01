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
