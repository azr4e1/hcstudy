package content

import "testing"

func TestBank(t *testing.T) {
	b, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Rules) < 300 {
		t.Fatalf("only %d rules", len(b.Rules))
	}
	topics := map[string]bool{}
	for _, tp := range Topics {
		topics[tp] = true
	}
	ids := map[string]bool{}
	for _, q := range b.Questions {
		if ids[q.ID] {
			t.Errorf("duplicate id %s", q.ID)
		}
		ids[q.ID] = true
		if !topics[q.Topic] {
			t.Errorf("%s: unknown topic %q", q.ID, q.Topic)
		}
		if len(q.Options) != 4 || q.Answer < 0 || q.Answer >= 4 {
			t.Errorf("%s: bad options", q.ID)
		}
		seen := map[string]bool{}
		for _, o := range q.Options {
			if seen[o] {
				t.Errorf("%s: duplicate option %q", q.ID, o)
			}
			seen[o] = true
		}
		if q.Rule != "" && b.RuleByID[q.Rule] == nil {
			t.Errorf("%s: unknown rule %q", q.ID, q.Rule)
		}
	}
	for _, tp := range Topics {
		n := 0
		for _, q := range b.Curated() {
			if q.Topic == tp {
				n++
			}
		}
		if n < 4 {
			t.Errorf("topic %q has only %d curated questions", tp, n)
		}
	}
	if len(b.Search("fog lights")) == 0 {
		t.Error("search found nothing for 'fog lights'")
	}
}
