package content

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Generate derives recall questions from the rule text:
//
//   - "Legal or advice?" gap-fills: the theory test (and the law) cares a lot
//     about whether something is a MUST (an offence) or a should (advice).
//   - Numeric gap-fills: distances, speeds, times and ages are the most
//     commonly examined facts, and the easiest to forget.
func Generate(rules []Rule) []Question {
	numPool := collectNumbers(rules)
	var out []Question
	for _, r := range rules {
		sentences := sentencesOf(r.Text)
		topic := chapterTopic[r.Chapter]
		if topic == "" {
			topic = "Rules of the road"
		}
		mustN, shouldN, numN := 0, 0, 0
		for _, s := range sentences {
			if mustN < 2 {
				if q, ok := modalQuestion(r, s, true); ok {
					q.ID = fmt.Sprintf("g:must:%s:%d", r.ID, mustN)
					q.Topic = topic
					out = append(out, q)
					mustN++
					continue
				}
			}
			if shouldN < 1 {
				if q, ok := modalQuestion(r, s, false); ok {
					q.ID = fmt.Sprintf("g:should:%s:%d", r.ID, shouldN)
					q.Topic = topic
					out = append(out, q)
					shouldN++
					continue
				}
			}
			if numN < 2 {
				if q, ok := numberQuestion(r, s, numPool); ok {
					q.ID = fmt.Sprintf("g:num:%s:%d", r.ID, numN)
					q.Topic = topic
					out = append(out, q)
					numN++
				}
			}
		}
	}
	return out
}

var (
	reParenNum = regexp.MustCompile(`\s*\([^)]*\d[^)]*\)`)
	reSpaces   = regexp.MustCompile(`\s+`)
	reSentEnd  = regexp.MustCompile(`([.!?])\s+([A-Z])`)
)

// sentencesOf splits a rule into self-contained sentences. Bullet points are
// joined to the stem that introduces them ("You MUST NOT" + "• use fog lights…").
func sentencesOf(text string) []string {
	var out []string
	lines := strings.Split(text, "\n")
	stem := ""
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "Law") || strings.HasPrefix(ln, "Rule ") {
			continue
		}
		if strings.HasPrefix(ln, "•") || strings.HasPrefix(ln, "○") {
			item := strings.TrimSpace(strings.TrimLeft(ln, "•○ "))
			// only the first sentence of a bullet belongs to the stem
			parts := splitSentences(item)
			if len(parts) > 0 && stem != "" {
				out = append(out, stem+" "+strings.TrimRight(parts[0], ".;")+".")
			}
			continue
		}
		parts := splitSentences(ln)
		if len(parts) == 0 {
			continue
		}
		last := parts[len(parts)-1]
		if !strings.HasSuffix(last, ".") && !strings.HasSuffix(last, ")") {
			stem = strings.TrimRight(last, ":")
			parts = parts[:len(parts)-1]
		} else {
			stem = ""
		}
		out = append(out, parts...)
	}
	return out
}

func splitSentences(s string) []string {
	s = reSentEnd.ReplaceAllString(s, "$1\x00$2")
	var out []string
	for _, p := range strings.Split(s, "\x00") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func clean(s string) string {
	s = reParenNum.ReplaceAllString(s, "")
	return strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
}

var modals = []string{"MUST NOT", "MUST", "should not", "should"}

func modalQuestion(r Rule, s string, legal bool) (Question, bool) {
	s = clean(s)
	if len(s) < 35 || len(s) > 240 {
		return Question{}, false
	}
	count := strings.Count(s, "MUST") + strings.Count(s, " should ")
	if count != 1 {
		return Question{}, false
	}
	var key string
	if legal {
		switch {
		case strings.Contains(s, "MUST NOT "):
			key = "MUST NOT"
		case strings.Contains(s, "MUST "):
			key = "MUST"
		default:
			return Question{}, false
		}
	} else {
		switch {
		case strings.Contains(s, " should not "):
			key = "should not"
		case strings.Contains(s, " should "):
			key = "should"
		default:
			return Question{}, false
		}
		// "should" sentences that already contain "not" right after are ambiguous
		if strings.Contains(s, " should never ") {
			return Question{}, false
		}
	}
	gapped := strings.Replace(s, key, "_____", 1)
	explain := ""
	if strings.HasPrefix(key, "MUST") {
		explain = fmt.Sprintf("The Code says “%s”: this is a legal requirement. Breaking it is a criminal offence (fine, points, disqualification or worse).", key)
	} else {
		explain = fmt.Sprintf("The Code says “%s”: this is advice, not a legal requirement on its own, but ignoring it can be used as evidence against you in court.", key)
	}
	return Question{
		Rule:      r.ID,
		Q:         fmt.Sprintf("%s: legal requirement or advice? Fill the gap:\n“%s”", r.Label(), gapped),
		Options:   []string{key, other(key, 0), other(key, 1), other(key, 2)},
		Answer:    0,
		Explain:   explain,
		Generated: true,
	}, true
}

func other(key string, i int) string {
	var o []string
	for _, m := range modals {
		if m != key {
			o = append(o, m)
		}
	}
	return o[i]
}

var units = `mph|metres|metre|feet|seconds|minutes|hours|days|years|tonnes|mm|cm|kW|cc|per cent|%`
var reNum = regexp.MustCompile(`\b(\d+(?:\.\d+)?)\s?(` + units + `)\b`)

func collectNumbers(rules []Rule) map[string][]float64 {
	seen := map[string]map[float64]bool{}
	for _, r := range rules {
		for _, m := range reNum.FindAllStringSubmatch(clean(r.Text), -1) {
			v, err := strconv.ParseFloat(m[1], 64)
			if err != nil {
				continue
			}
			u := normUnit(m[2])
			if seen[u] == nil {
				seen[u] = map[float64]bool{}
			}
			seen[u][v] = true
		}
	}
	out := map[string][]float64{}
	for u, vs := range seen {
		for v := range vs {
			out[u] = append(out[u], v)
		}
		sort.Float64s(out[u])
	}
	return out
}

func normUnit(u string) string {
	if u == "metre" {
		return "metres"
	}
	return u
}

func numberQuestion(r Rule, s string, pool map[string][]float64) (Question, bool) {
	s = clean(s)
	if len(s) < 35 || len(s) > 260 {
		return Question{}, false
	}
	if strings.ContainsAny(s, "†") || strings.Contains(s, "Correct child") {
		return Question{}, false // mangled table text
	}
	loc := reNum.FindStringSubmatchIndex(s)
	if loc == nil || (loc[0] > 0 && strings.ContainsAny(s[loc[0]-1:loc[0]], "–-")) {
		return Question{}, false
	}
	if loc[0] >= 3 && strings.ContainsAny(s[loc[0]-3:loc[0]], "–-") {
		return Question{}, false // part of a range like "5–6 cm"
	}
	// skip years like "1997", dates and legal citations
	valStr := s[loc[2]:loc[3]]
	unit := normUnit(s[loc[4]:loc[5]])
	v, err := strconv.ParseFloat(valStr, 64)
	if err != nil || (unit == "years" && v > 100) {
		return Question{}, false
	}
	answer := s[loc[0]:loc[1]]
	gapped := s[:loc[0]] + "_____" + s[loc[1]:]
	opts := []string{answer}
	for _, d := range distractors(v, pool[unit]) {
		opts = append(opts, formatNum(d, s[loc[4]:loc[5]], answer))
	}
	if len(opts) < 4 {
		return Question{}, false
	}
	return Question{
		Rule:      r.ID,
		Q:         fmt.Sprintf("%s: fill the gap:\n“%s”", r.Label(), gapped),
		Options:   opts[:4],
		Answer:    0,
		Explain:   fmt.Sprintf("%s says %s. Numbers like this come up often in the theory test, so make up a memory hook for it.", r.Label(), answer),
		Generated: true,
	}, true
}

// distractors picks three plausible wrong values: others of the same unit from
// the Code, closest in magnitude, falling back to simple multiples.
func distractors(v float64, pool []float64) []float64 {
	type cand struct {
		v, d float64
	}
	var cs []cand
	for _, p := range pool {
		if p == v || p <= 0 {
			continue
		}
		cs = append(cs, cand{p, math.Abs(math.Log(p / math.Max(v, 0.1)))})
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].d < cs[j].d })
	var out []float64
	used := map[float64]bool{v: true}
	for _, c := range cs {
		if len(out) == 3 {
			break
		}
		if c.d > 1.5 { // too far off to be plausible
			break
		}
		out = append(out, c.v)
		used[c.v] = true
	}
	for _, f := range []float64{2, 0.5, 1.5, 3, 4} {
		if len(out) == 3 {
			break
		}
		c := v * f
		if v >= 2 {
			c = math.Round(c)
		}
		if !used[c] && c > 0 {
			out = append(out, c)
			used[c] = true
		}
	}
	return out
}

func formatNum(v float64, unit, like string) string {
	n := strconv.FormatFloat(v, 'f', -1, 64)
	switch unit {
	case "metre", "metres":
		unit = "metres"
		if v == 1 {
			unit = "metre"
		}
	case "years":
		if v == 1 {
			unit = "year"
		}
	}
	sep := " "
	if !strings.Contains(like, " ") {
		sep = ""
	}
	return n + sep + unit
}
