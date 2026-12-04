// Package store persists study progress and implements the spaced-repetition
// scheduler (an SM-2 variant, the algorithm behind Anki/SuperMemo).
package store

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type Grade int

const (
	Again Grade = iota + 1 // wrong / forgot
	Hard                   // right but struggled
	Good                   // right
	Easy                   // right, instantly
)

// Card is the memory state of one question.
type Card struct {
	Reps     int       `json:"reps"`     // consecutive successful reviews
	Interval float64   `json:"interval"` // days
	Ease     float64   `json:"ease"`
	Due      time.Time `json:"due"`
	Lapses   int       `json:"lapses"`
	Seen     int       `json:"seen"`
	Correct  int       `json:"correct"`
	Last     time.Time `json:"last"`
	Intro    string    `json:"intro"` // day first studied
}

// Mature cards have been remembered over a 3-week gap: you've likely got them.
func (c *Card) Mature() bool { return c.Interval >= 21 }

// Weak cards have been forgotten at least once and have not yet recovered.
// A card counts as recovered after three successful reviews in a row that
// have pushed its interval out to a week or more.
func (c *Card) Weak() bool {
	if c.Lapses == 0 {
		return false
	}
	return !(c.Reps >= 3 && c.Interval >= 7)
}

type MockResult struct {
	When    time.Time         `json:"when"`
	Score   int               `json:"score"`
	Total   int               `json:"total"`
	Seconds int               `json:"seconds"`
	ByTopic map[string][2]int `json:"by_topic"` // topic -> [correct, total]
}

type Progress struct {
	Cards     map[string]*Card `json:"cards"`
	Mocks     []MockResult     `json:"mocks"`
	ReadRules map[string]bool  `json:"read_rules"`
	Days      map[string]int   `json:"days"` // yyyy-mm-dd -> answers given
	NewPerDay int              `json:"new_per_day"`
	ExamDate  string           `json:"exam_date,omitempty"` // yyyy-mm-dd
	Hide      map[string]bool  `json:"hidden,omitempty"`    // questions the user suspended
	MockSeen  map[string]int   `json:"mock_seen,omitempty"` // question id -> mocks it has appeared in

	path string
}

func DefaultPath() string {
	dir := os.Getenv("XDG_DATA_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dir, "hcstudy", "progress.json")
}

func Load(path string) (*Progress, error) {
	p := &Progress{path: path}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(data, p); err != nil {
			return nil, err
		}
	}
	if p.Cards == nil {
		p.Cards = map[string]*Card{}
	}
	if p.ReadRules == nil {
		p.ReadRules = map[string]bool{}
	}
	if p.Days == nil {
		p.Days = map[string]int{}
	}
	if p.Hide == nil {
		p.Hide = map[string]bool{}
	}
	if p.MockSeen == nil {
		p.MockSeen = map[string]int{}
	}
	if p.NewPerDay == 0 {
		p.NewPerDay = 20
	}
	return p, nil
}

func (p *Progress) Save() error {
	if err := os.MkdirAll(filepath.Dir(p.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", " ")
	if err != nil {
		return err
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p.path)
}

func (p *Progress) Path() string { return p.path }

func Day(t time.Time) string { return t.Format("2006-01-02") }

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// daysBetween is the number of calendar days from a to b in b's location.
func daysBetween(a, b time.Time) int {
	a = startOfDay(a.In(b.Location()))
	return int(math.Round(startOfDay(b).Sub(a).Hours() / 24))
}

// Review records an answer and reschedules the card.
//
// A correct answer given before the card is due only earns the share of the
// interval growth that the time actually waited justifies: nothing at all for
// a repeat on the same day, otherwise growth scaled by elapsed/scheduled days.
func (p *Progress) Review(id string, g Grade, now time.Time) *Card {
	c := p.Cards[id]
	if c == nil {
		c = &Card{Ease: 2.5}
		p.Cards[id] = c
	}
	if c.Seen == 0 {
		c.Intro = Day(now)
	}
	// state before this review, needed to judge early reviews
	prevLast, prevDue, prevInterval := c.Last, c.Due, c.Interval
	early := c.Reps > 0 && now.Before(prevDue)
	c.Seen++
	c.Last = now
	p.Days[Day(now)]++

	switch g {
	case Again:
		c.Lapses++
		c.Reps = 0
		c.Interval = 0
		c.Ease = math.Max(1.3, c.Ease-0.2)
		c.Due = now // stays due: it comes back in this session and today
		return c
	}
	if early && daysBetween(prevLast, now) <= 0 {
		// repeated on the day it was last reviewed: no evidence of longer
		// retention, so the schedule stays exactly as it was
		c.Correct++
		return c
	}
	switch g {
	case Hard:
		c.Correct++
		c.Ease = math.Max(1.3, c.Ease-0.15)
		if c.Reps == 0 {
			c.Interval = 1
		} else {
			c.Interval = math.Max(1, c.Interval*1.2)
		}
	case Good:
		c.Correct++
		switch c.Reps {
		case 0:
			c.Interval = 1
		case 1:
			c.Interval = 3
		default:
			c.Interval = c.Interval * c.Ease
		}
	case Easy:
		c.Correct++
		c.Ease += 0.15
		if c.Reps == 0 {
			c.Interval = 4
		} else {
			c.Interval = c.Interval * c.Ease * 1.3
		}
	}
	if early {
		frac := 0.0
		if scheduled := daysBetween(prevLast, prevDue); scheduled > 0 {
			frac = float64(daysBetween(prevLast, now)) / float64(scheduled)
		}
		frac = math.Min(1, math.Max(0, frac))
		c.Interval = math.Max(prevInterval, prevInterval+(c.Interval-prevInterval)*frac)
	}
	c.Reps++
	c.Interval = p.capForExam(c.Interval, now)
	c.Due = startOfDay(now).AddDate(0, 0, int(math.Round(c.Interval)))
	return c
}

// capForExam keeps every interval short enough that each card is seen at
// least once more shortly before the exam, which is what matters for passing.
// An exam date in the past is ignored.
func (p *Progress) capForExam(interval float64, now time.Time) float64 {
	if p.ExamDate == "" {
		return interval
	}
	exam, err := time.ParseInLocation("2006-01-02", p.ExamDate, now.Location())
	if err != nil {
		return interval
	}
	left := math.Round(exam.Sub(startOfDay(now)).Hours() / 24)
	if left < 0 {
		return interval // the exam date has passed: it no longer constrains anything
	}
	if left <= 1 {
		return 1
	}
	max := math.Max(1, left/2)
	return math.Min(interval, max)
}

// Lapse marks a card as forgotten without counting a review session answer
// twice (used to feed mock test mistakes into the review queue).
func (p *Progress) Lapse(id string, now time.Time) {
	c := p.Review(id, Again, now)
	if c.Seen == 1 {
		c.Intro = "mock" // don't let mock mistakes use up today's new-question allowance
	}
}

// DueIDs returns the ids of seen cards that are due, most overdue first.
func (p *Progress) DueIDs(now time.Time, valid func(string) bool) []string {
	var ids []string
	for id, c := range p.Cards {
		if p.Hide[id] || !valid(id) {
			continue
		}
		if !c.Due.After(now) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		return p.Cards[ids[i]].Due.Before(p.Cards[ids[j]].Due)
	})
	return ids
}

// NewToday is how many new cards were introduced today.
func (p *Progress) NewToday(now time.Time) int {
	n := 0
	today := Day(now)
	for _, c := range p.Cards {
		if c.Intro == today {
			n++
		}
	}
	return n
}

// Streak counts consecutive study days ending today (or yesterday).
func (p *Progress) Streak(now time.Time) int {
	d := startOfDay(now)
	if p.Days[Day(d)] == 0 {
		d = d.AddDate(0, 0, -1)
	}
	n := 0
	for p.Days[Day(d)] > 0 {
		n++
		d = d.AddDate(0, 0, -1)
	}
	return n
}

// DaysToExam is the number of days until the exam; negative once it has passed.
func (p *Progress) DaysToExam(now time.Time) (int, bool) {
	if p.ExamDate == "" {
		return 0, false
	}
	exam, err := time.ParseInLocation("2006-01-02", p.ExamDate, now.Location())
	if err != nil {
		return 0, false
	}
	return int(math.Round(exam.Sub(startOfDay(now)).Hours() / 24)), true
}
