package content

import (
	"fmt"
	"hash/fnv"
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
	seen := map[string]bool{} // gapped text already used, across all rules
	add := func(q Question, kind, topic string, r Rule) bool {
		key := strings.ToLower(q.Q[strings.Index(q.Q, "\n")+1:])
		if seen[key] {
			return false
		}
		seen[key] = true
		// The id is derived from the sentence, not its position, so it stays
		// stable when the rule text or the generator changes around it.
		h := fnv.New32a()
		h.Write([]byte(key))
		q.ID = fmt.Sprintf("g:%s:%s:%06x", kind, r.ID, h.Sum32()&0xffffff)
		q.Topic = topic
		out = append(out, q)
		return true
	}
	for _, r := range rules {
		topic, ok := generatedTopic(r)
		if !ok {
			continue
		}
		mustN, shouldN, numN := 0, 0, 0
		numAnswers := map[string]bool{}
		for _, s := range sentencesOf(r.Text) {
			if mustN < 2 {
				if q, ok := modalQuestion(r, s, true); ok && add(q, "must", topic, r) {
					mustN++
				}
			}
			if shouldN < 1 {
				if q, ok := modalQuestion(r, s, false); ok && add(q, "should", topic, r) {
					shouldN++
				}
			}
			if numN < 2 {
				if q, ok := numberQuestion(r, s, numPool); ok && !numAnswers[q.Options[0]] && add(q, "num", topic, r) {
					numAnswers[q.Options[0]] = true
					numN++
				}
			}
		}
	}
	return out
}

// Chapters written for other road users. Their rules stay readable in the
// app, but drilling them word for word doesn't help with the car theory test.
var notForDrivers = map[string]bool{
	"Rules for pedestrians":                     true,
	"Powered wheelchairs and mobility scooters": true,
	"Rules about animals":                       true,
	"Rules for cyclists":                        true,
	"Rules for motorcyclists":                   true,
}

// annexTopic gives the DVSA topic for each annex worth generating from.
// Annexes 1 (bicycles), 2 (motorcycle licences) and 4 (list of laws) are skipped.
var annexTopic = map[string]string{
	"A3": "Documents",
	"A5": "Documents",
	"A6": "Safety and your vehicle",
	"A7": "Incidents, accidents and emergencies",
	"A8": "Attitude",
}

// generatedTopic reports the topic for a rule's generated questions, or false
// if no questions should be generated from it.
func generatedTopic(r Rule) (string, bool) {
	if strings.HasPrefix(r.ID, "A") {
		t, ok := annexTopic[r.ID]
		return t, ok
	}
	if notForDrivers[r.Chapter] {
		return "", false
	}
	if t := chapterTopic[r.Chapter]; t != "" {
		return t, true
	}
	return "Rules of the road", true
}

var (
	reParenNum = regexp.MustCompile(`\s*\([^)]*\d[^)]*\)`)
	reSpaces   = regexp.MustCompile(`\s+`)
	reSentEnd  = regexp.MustCompile(`([.!?])\s+([A-Z])`)
)

// sentencesOf splits a rule into self-contained sentences. In the rule text
// each paragraph and each bullet is one line. A paragraph that ends without a
// full stop ("You MUST NOT", "When taking any intermediate exit, …") is the
// stem of the bullets below it and is joined to each of them; any other
// paragraph ends the list, so a stem never leaks into a later list.
func sentencesOf(text string) []string {
	var out []string
	stem := ""
	for _, ln := range strings.Split(text, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "Law") || strings.HasPrefix(ln, "†") {
			continue
		}
		if strings.HasPrefix(ln, "•") || strings.HasPrefix(ln, "○") {
			item := strings.TrimSpace(strings.TrimLeft(ln, "•○ "))
			if strings.Contains(item, " – ") && strings.Contains(item, ": ") {
				continue // table row
			}
			parts := splitSentences(item)
			if len(parts) == 0 {
				continue
			}
			// only the first sentence of a bullet belongs to the stem
			first := strings.TrimRight(parts[0], ".;,") + "."
			switch {
			case strings.HasSuffix(first, " or.") || strings.HasSuffix(first, " and."):
				// "…, or" runs on into the next bullet
			case stem == "":
				// a list without a usable stem: its items are fragments
			case ownSubject(first, stem):
				out = append(out, strings.ToUpper(first[:1])+first[1:])
			default:
				out = append(out, stem+" "+first)
			}
			continue
		}
		parts := splitSentences(ln)
		if len(parts) == 0 {
			continue
		}
		last := parts[len(parts)-1]
		if strings.HasSuffix(last, ".") || strings.HasSuffix(last, ")") || strings.HasSuffix(last, "?") {
			stem = ""
		} else {
			stem = strings.TrimRight(last, ":")
			parts = parts[:len(parts)-1]
			if !startsUpper(stem) || len(strings.Fields(stem)) < 2 {
				stem = "" // a sub-heading ("Bleeding"), not the start of a sentence
			}
		}
		for _, p := range parts {
			if startsUpper(p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// ownSubject reports whether a bullet already says who should do what
// ("you should wait behind…") under a stem that says it too ("You should").
func ownSubject(item, stem string) bool {
	if !strings.HasPrefix(item, "you ") {
		return false
	}
	st := strings.ToLower(stem)
	return strings.HasSuffix(st, "should") || strings.HasSuffix(st, "must") || strings.HasSuffix(st, "must not")
}

func startsUpper(s string) bool {
	return s != "" && s[0] >= 'A' && s[0] <= 'Z'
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
	// "the signal should have been cancelled" is an expectation, not advice
	if strings.Contains(s, " should have ") || strings.Contains(s, "‘") {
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
	if strings.ContainsAny(s, "†") || !strings.HasSuffix(s, ".") {
		return Question{}, false // footnote or fragment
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
		if p == v || p <= 0 || !sameGrain(v, p) {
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
		if c.d > 1.1 { // more than 3x away: too far off to be plausible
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

// sameGrain keeps distractors as "round" as the answer: a whole number is not
// offered against 5.8, nor 28 against a multiple of five.
func sameGrain(v, p float64) bool {
	whole := func(x float64) bool { return x == math.Trunc(x) }
	if whole(v) != whole(p) {
		return false
	}
	if whole(v) && v >= 10 && math.Mod(v, 5) == 0 {
		return math.Mod(p, 5) == 0
	}
	return true
}

func formatNum(v float64, unit, like string) string {
	n := strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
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
