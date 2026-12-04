package content

import (
	"regexp"
	"strings"
	"testing"
)

// These checks guard the output of tools/extract.py. The PDF has no real
// spaces around bold text and links, sets tables in narrow columns and puts
// image captions in the text flow; each of those once leaked into rules.json.
func TestRuleTextClean(t *testing.T) {
	b, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	bad := map[string]*regexp.Regexp{
		"word glued to MUST/DO NOT":   regexp.MustCompile(`[a-z](MUST|DO NOT)|(MUST|NOT)[a-z]`),
		"missing space after a stop":  regexp.MustCompile(`[a-z]{2}[.;:,][A-Z][a-z]`),
		"Law citation glued":          regexp.MustCompile(`Laws?[A-Z(]`),
		"Law citation not on a line":  regexp.MustCompile(`[^\n]Laws? [A-Z]{2,}`),
		"image caption":               regexp.MustCompile(`(^|\n)Rule (\d+|H\d): `),
		"space before punctuation":    regexp.MustCompile(` [,.;:)]|\( `),
		"number glued to unit":        regexp.MustCompile(`\d(mph|km/h)`),
		"download link":               regexp.MustCompile(`[Dd]ownload ‘`),
		"double space or tab":         regexp.MustCompile(`  |\t`),
		"zero-width or odd character": regexp.MustCompile(`[\x{200b}\x{00a0}\x{00ad}\x{fb00}-\x{fb04}●]`),
		"word broken in a table cell": regexp.MustCompile(`Built-u |carriagewa |Motorw `),
	}
	for _, r := range b.Rules {
		if strings.TrimSpace(r.Text) != r.Text || r.Text == "" {
			t.Errorf("%s: empty or untrimmed text", r.Label())
		}
		for what, re := range bad {
			if m := re.FindStringIndex(r.Text); m != nil {
				lo, hi := max(0, m[0]-30), min(len(r.Text), m[1]+30)
				t.Errorf("%s: %s: …%s…", r.Label(), what, strings.ToValidUTF8(r.Text[lo:hi], ""))
			}
		}
	}
}

// Words that the old extraction glued together or split apart.
func TestRuleTextWords(t *testing.T) {
	b, _ := Load()
	var all strings.Builder
	for _, r := range b.Rules {
		all.WriteString(r.Text)
		all.WriteString("\n")
	}
	text := all.String()
	for _, w := range []string{
		"Ifyou", "theroad", "Tailgatingis", "couplingdevice", "atall", "beingtowed", "ontoa",
		"over load", "else where", "re joining", "cap able", "near by", "Further more", "lay out",
	} {
		if regexp.MustCompile(`\b` + regexp.QuoteMeta(w) + `\b`).MatchString(text) {
			t.Errorf("rule text contains %q", w)
		}
	}
}

func TestRuleStructure(t *testing.T) {
	b, _ := Load()
	get := func(id string) string {
		r := b.RuleByID[id]
		if r == nil {
			t.Fatalf("rule %s missing", id)
		}
		return r.Text
	}
	// sub-headings start their own paragraph instead of ending the previous bullet
	if !strings.Contains(get("186"), "\nWhen taking any intermediate exit, unless signs or markings indicate otherwise\n") {
		t.Error("Rule 186: 'intermediate exit' is not its own paragraph")
	}
	if !strings.Contains(get("98"), "\nDuring towing. As a driver\n") {
		t.Error("Rule 98: 'During towing' is not its own paragraph")
	}
	// lists the PDF printed inline with " - " are rebuilt as bullets
	if !strings.Contains(get("44"), "difficult or dangerous, you can\n• stop on the left-hand side of the road and wait for a safe gap in the traffic\n• negotiate the turn as a pedestrian") {
		t.Error("Rule 44: the options for turning right are not a bullet list")
	}
	if !strings.Contains(get("55"), "If you use them you should\n• keep to the left") {
		t.Error("Rule 55: the roundabout advice is not a bullet list")
	}
	// tables are one line per row with the column headers repeated
	for _, want := range []string{
		"• Cars & motorcycles (including car derived vans up to 2 tonnes maximum laden weight) – Built-up areas: 30 mph (48 km/h); Single carriageways: 60 mph (96 km/h); Dual carriageways: 70 mph (112 km/h); Motorways: 70 mph (112 km/h)",
		"• Cars towing caravans or trailers (including car derived vans and motorcycles) – Built-up areas: 30 mph (48 km/h); Single carriageways: 50 mph (80 km/h); Dual carriageways: 60 mph (96 km/h); Motorways: 60 mph (96 km/h)",
	} {
		if !strings.Contains(get("124"), want) {
			t.Errorf("Rule 124 speed limit table: missing row %q", want)
		}
	}
	if !strings.Contains(get("99"), "• Adult passengers aged 14 and over – Front seat: Seat belt MUST be worn if available; Rear seat: Seat belt MUST be worn if available; Who is responsible: Passenger") {
		t.Error("Rule 99: seat belt table row missing")
	}
	if !strings.Contains(get("A5"), "• Dangerous driving – Maximum penalty: 2 years’ imprisonment / Unlimited fine / Obligatory disqualification; Penalty points: 3 to 11 (if exceptionally not disqualified)") {
		t.Error("Annex 5: penalty table row missing")
	}
	// the stopping distance diagram is an image in the PDF
	if !strings.Contains(get("126"), "• 70 mph: 21 metres + 75 metres = 96 metres (315 feet)") {
		t.Error("Rule 126: stopping distances missing")
	}
	// annexes start with their own text, not with the tail of their title
	for id, start := range map[string]string{
		"A2": "If you have a provisional motorcycle licence",
		"A3": "Documents\nDriving licence.",
		"A6": "Vehicle maintenance\nTake special care",
		"A7": "The following information was compiled",
		"A8": "This code will help you drive safely",
	} {
		if !strings.HasPrefix(get(id), start) {
			t.Errorf("%s starts with %q", id, get(id)[:60])
		}
	}
	if len(b.Rules) != 318 {
		t.Errorf("%d rules, want 307 + H1–H3 + 8 annexes", len(b.Rules))
	}
}
