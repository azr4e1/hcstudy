// Package content holds the Highway Code text and the question bank.
//
// rules.json is generated from the PDF in assets/ by tools/extract.py.
// questions.json is a hand-written bank of theory-test style questions, each
// tied to the rule it comes from. On top of that, Generate() derives extra
// recall questions straight from the rule text (MUST/should wording and
// numeric facts), so every rule can be practised, not just the curated ones.
package content

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

//go:embed rules.json
var rulesJSON []byte

//go:embed questions.json
var questionsJSON []byte

type Rule struct {
	ID      string `json:"id"`
	Chapter string `json:"chapter"`
	Section string `json:"section"`
	Title   string `json:"title"`
	Text    string `json:"text"`
}

// Label is a short human name, e.g. "Rule 126" or "Annex 7".
func (r Rule) Label() string {
	switch {
	case strings.HasPrefix(r.ID, "A"):
		return "Annex " + r.ID[1:]
	default:
		return "Rule " + r.ID
	}
}

// Heading is the label plus a title if we have one.
func (r Rule) Heading() string {
	if r.Title != "" {
		if strings.HasPrefix(r.ID, "A") {
			return r.Title
		}
		return r.Label() + " · " + r.Title
	}
	return r.Label() + " · " + firstWords(r.Text, 8)
}

type Question struct {
	ID        string   `json:"id"`
	Topic     string   `json:"topic"`
	Rule      string   `json:"rule"`
	Q         string   `json:"q"`
	Options   []string `json:"options"`
	Answer    int      `json:"answer"`
	Explain   string   `json:"explain"`
	Generated bool     `json:"-"`
}

// Topics are the 14 DVSA car theory test topic areas.
var Topics = []string{
	"Alertness",
	"Attitude",
	"Safety and your vehicle",
	"Safety margins",
	"Hazard awareness",
	"Vulnerable road users",
	"Other types of vehicle",
	"Vehicle handling",
	"Motorway rules",
	"Rules of the road",
	"Road and traffic signs",
	"Documents",
	"Incidents, accidents and emergencies",
	"Vehicle loading",
}

// Highway Code chapters that are less relevant to car drivers but still useful.
var ChapterOrder = []string{
	"Introduction: Hierarchy of road users",
	"Rules for pedestrians",
	"Powered wheelchairs and mobility scooters",
	"Rules about animals",
	"Rules for cyclists",
	"Rules for motorcyclists",
	"Rules for drivers and motorcyclists",
	"General rules, techniques and advice",
	"Using the road",
	"Road users requiring extra care",
	"Driving in adverse weather",
	"Waiting and parking",
	"Motorways",
	"Breakdowns and incidents",
	"Road works, level crossings and tramways",
	"Annexes",
}

// chapterTopic maps a chapter to the DVSA topic its generated questions belong to.
var chapterTopic = map[string]string{
	"Introduction: Hierarchy of road users":     "Vulnerable road users",
	"Rules for pedestrians":                     "Vulnerable road users",
	"Powered wheelchairs and mobility scooters": "Vulnerable road users",
	"Rules about animals":                       "Vulnerable road users",
	"Rules for cyclists":                        "Vulnerable road users",
	"Rules for motorcyclists":                   "Other types of vehicle",
	"Rules for drivers and motorcyclists":       "Safety and your vehicle",
	"General rules, techniques and advice":      "Rules of the road",
	"Using the road":                            "Rules of the road",
	"Road users requiring extra care":           "Vulnerable road users",
	"Driving in adverse weather":                "Safety margins",
	"Waiting and parking":                       "Rules of the road",
	"Motorways":                                 "Motorway rules",
	"Breakdowns and incidents":                  "Incidents, accidents and emergencies",
	"Road works, level crossings and tramways":  "Rules of the road",
	"Annexes": "Documents",
}

type Bank struct {
	Rules     []Rule
	RuleByID  map[string]*Rule
	Questions []Question // curated + generated
	ByID      map[string]*Question
	ByRule    map[string][]string // rule id -> question ids
}

func Load() (*Bank, error) {
	var rf struct {
		Rules []Rule `json:"rules"`
	}
	if err := json.Unmarshal(rulesJSON, &rf); err != nil {
		return nil, fmt.Errorf("rules.json: %w", err)
	}
	var qs []Question
	if err := json.Unmarshal(questionsJSON, &qs); err != nil {
		return nil, fmt.Errorf("questions.json: %w", err)
	}
	b := &Bank{Rules: rf.Rules, RuleByID: map[string]*Rule{}, ByID: map[string]*Question{}, ByRule: map[string][]string{}}
	for i := range b.Rules {
		b.RuleByID[b.Rules[i].ID] = &b.Rules[i]
	}
	for i := range qs {
		qs[i].ID = "q:" + qs[i].ID
	}
	qs = append(qs, Generate(b.Rules)...)
	b.Questions = qs
	for i := range b.Questions {
		q := &b.Questions[i]
		b.ByID[q.ID] = q
		if q.Rule != "" {
			b.ByRule[q.Rule] = append(b.ByRule[q.Rule], q.ID)
		}
	}
	return b, nil
}

// Chapters returns chapter names in Highway Code order with their rules.
func (b *Bank) Chapters() []string {
	seen := map[string]bool{}
	for _, r := range b.Rules {
		seen[r.Chapter] = true
	}
	var out []string
	for _, c := range ChapterOrder {
		if seen[c] {
			out = append(out, c)
		}
	}
	return out
}

func (b *Bank) RulesIn(chapter string) []*Rule {
	var out []*Rule
	for i := range b.Rules {
		if b.Rules[i].Chapter == chapter {
			out = append(out, &b.Rules[i])
		}
	}
	return out
}

// Curated returns only the hand-written theory-test style questions.
func (b *Bank) Curated() []*Question {
	var out []*Question
	for i := range b.Questions {
		if !b.Questions[i].Generated {
			out = append(out, &b.Questions[i])
		}
	}
	return out
}

// TopicOf returns the topic of a question.
func (b *Bank) TopicCounts() map[string]int {
	m := map[string]int{}
	for _, q := range b.Questions {
		m[q.Topic]++
	}
	return m
}

// Search finds rules whose text contains every word of the query.
func (b *Bank) Search(query string) []*Rule {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil
	}
	type hit struct {
		r     *Rule
		score int
	}
	var hits []hit
	for i := range b.Rules {
		r := &b.Rules[i]
		hay := strings.ToLower(r.Title + " " + r.Text)
		score := 0
		ok := true
		for _, w := range words {
			c := strings.Count(hay, w)
			if c == 0 {
				ok = false
				break
			}
			score += c
			if strings.Contains(strings.ToLower(r.Title), w) {
				score += 5
			}
		}
		if ok {
			hits = append(hits, hit{r, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := make([]*Rule, len(hits))
	for i, h := range hits {
		out[i] = h.r
	}
	return out
}

func firstWords(s string, n int) string {
	f := strings.Fields(s)
	if len(f) <= n {
		return strings.Join(f, " ")
	}
	return strings.Join(f[:n], " ") + "…"
}
