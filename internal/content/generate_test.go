package content

import (
	"regexp"
	"strings"
	"testing"
)

func generated(t *testing.T) []Question {
	t.Helper()
	b, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	var out []Question
	for _, q := range b.Questions {
		if q.Generated {
			out = append(out, q)
		}
	}
	if len(out) < 150 {
		t.Fatalf("only %d generated questions", len(out))
	}
	return out
}

func gapText(q Question) string {
	return q.Q[strings.Index(q.Q, "\n")+1:]
}

func TestSentencesOfResetsStem(t *testing.T) {
	text := strings.Join([]string{
		"Signals and position. When taking the first exit, unless signs indicate otherwise",
		"• signal left and approach in the left-hand lane",
		"• keep to the left on the roundabout.",
		"When taking any intermediate exit, unless signs indicate otherwise",
		"• you should not normally need to signal on approach",
		"Bleeding",
		"• stray item under a heading",
		"You should",
		"• you should wait behind the cyclist",
		"• Cars – Built-up areas: 30 mph (48 km/h); Motorways: 70 mph (112 km/h)",
		"Law RTA 1988 sect 36",
	}, "\n")
	got := sentencesOf(text)
	want := []string{
		"Signals and position.",
		"When taking the first exit, unless signs indicate otherwise signal left and approach in the left-hand lane.",
		"When taking the first exit, unless signs indicate otherwise keep to the left on the roundabout.",
		"When taking any intermediate exit, unless signs indicate otherwise you should not normally need to signal on approach.",
		"You should wait behind the cyclist.",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("sentencesOf:\n got %q\nwant %q", got, want)
	}
}

// The roundabout rule once produced "when taking the first exit … you should
// not normally need to signal", which is the advice for intermediate exits.
func TestRoundaboutSignalQuestion(t *testing.T) {
	for _, q := range generated(t) {
		if q.Rule == "186" && strings.Contains(q.Q, "normally need to signal") &&
			!strings.Contains(q.Q, "intermediate exit") {
			t.Errorf("%s attaches the advice to the wrong exit: %s", q.ID, q.Q)
		}
	}
}

func TestGeneratedQuality(t *testing.T) {
	badOpt := regexp.MustCompile(`\d\.\d{3,}`)
	seen := map[string]string{}
	answers := map[string]string{}
	for _, q := range generated(t) {
		g := gapText(q)
		if strings.Count(g, "_____") != 1 {
			t.Errorf("%s: want exactly one gap: %s", q.ID, g)
		}
		body := strings.Trim(g, "“”")
		if !startsUpper(body) || !strings.HasSuffix(body, ".") {
			t.Errorf("%s: not a whole sentence: %s", q.ID, g)
		}
		for _, bad := range []string{" should have ", " or.", " and.", "†", "  "} {
			if strings.Contains(g, bad) {
				t.Errorf("%s: contains %q: %s", q.ID, bad, g)
			}
		}
		if prev, ok := seen[strings.ToLower(g)]; ok {
			t.Errorf("%s duplicates %s", q.ID, prev)
		}
		seen[strings.ToLower(g)] = q.ID
		if strings.HasPrefix(q.ID, "g:num:") {
			key := q.Rule + "|" + q.Options[0]
			if prev, ok := answers[key]; ok {
				t.Errorf("%s has the same answer as %s", q.ID, prev)
			}
			answers[key] = q.ID
		}
		for _, o := range q.Options {
			if badOpt.MatchString(o) {
				t.Errorf("%s: badly formatted option %q", q.ID, o)
			}
		}
	}
}

func TestGeneratedScope(t *testing.T) {
	b, _ := Load()
	for _, q := range generated(t) {
		r := b.RuleByID[q.Rule]
		if r == nil {
			t.Fatalf("%s: unknown rule", q.ID)
		}
		if notForDrivers[r.Chapter] {
			t.Errorf("%s comes from %q", q.ID, r.Chapter)
		}
		if want, ok := annexTopic[q.Rule]; strings.HasPrefix(q.Rule, "A") && (!ok || q.Topic != want) {
			t.Errorf("%s: annex topic %q, want %q", q.ID, q.Topic, want)
		}
	}
}

func TestGeneratedIDsStable(t *testing.T) {
	b, _ := Load()
	first := map[string]string{}
	for _, q := range Generate(b.Rules) {
		first[q.ID] = q.Q
	}
	// dropping an unrelated rule must not renumber the others
	for _, q := range Generate(b.Rules[10:]) {
		if text, ok := first[q.ID]; !ok || text != q.Q {
			t.Fatalf("%s changed when earlier rules were removed", q.ID)
		}
	}
}
