package ui

import (
	"math/rand"
	"sort"

	"github.com/azr4e1/hcstudy/internal/content"
)

const sessionCap = 60 // keep sessions short; several short sessions beat one long one

func (c *ctx) valid(id string) bool {
	q, ok := c.bank.ByID[id]
	return ok && q != nil && !c.prog.Hide[id]
}

// dueIDs are reviews waiting today.
func (c *ctx) dueIDs() []string {
	return c.prog.DueIDs(c.now(), c.valid)
}

// newIDs returns unseen questions in study order: curated theory-test
// questions first, interleaved across topics (mixing topics improves
// discrimination between similar rules), then the generated recall questions.
func (c *ctx) newIDs(filter func(*content.Question) bool) []string {
	byTopic := map[string][]string{}
	var gen []string
	for i := range c.bank.Questions {
		q := &c.bank.Questions[i]
		if _, seen := c.prog.Cards[q.ID]; seen || c.prog.Hide[q.ID] {
			continue
		}
		if filter != nil && !filter(q) {
			continue
		}
		if q.Generated {
			gen = append(gen, q.ID)
		} else {
			byTopic[q.Topic] = append(byTopic[q.Topic], q.ID)
		}
	}
	var out []string
	topics := append([]string(nil), content.Topics...)
	for t := range byTopic {
		if !contains(topics, t) {
			topics = append(topics, t)
		}
	}
	for _, t := range topics {
		rand.Shuffle(len(byTopic[t]), func(i, j int) { byTopic[t][i], byTopic[t][j] = byTopic[t][j], byTopic[t][i] })
	}
	for more := true; more; {
		more = false
		for _, t := range topics {
			if len(byTopic[t]) > 0 {
				out = append(out, byTopic[t][0])
				byTopic[t] = byTopic[t][1:]
				more = true
			}
		}
	}
	rand.Shuffle(len(gen), func(i, j int) { gen[i], gen[j] = gen[j], gen[i] })
	return append(out, gen...)
}

func (c *ctx) newAllowance() int {
	return max(0, c.prog.NewPerDay-c.prog.NewToday(c.now()))
}

// dailySession: all due reviews first (they're the ones about to be
// forgotten), then today's allowance of new questions, mixed in.
func (c *ctx) dailySession() []string {
	due := c.dueIDs()
	fresh := c.newIDs(nil)
	fresh = fresh[:min(len(fresh), c.newAllowance())]
	ids := append(due, fresh...)
	if len(ids) > sessionCap {
		ids = ids[:sessionCap]
	}
	// interleave reviews and new cards rather than all reviews then all new
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	return ids
}

// topicSession practises one topic: due cards, then unseen, then the weakest.
func (c *ctx) topicSession(match func(*content.Question) bool, size int) []string {
	var due, seen []string
	now := c.now()
	for i := range c.bank.Questions {
		q := &c.bank.Questions[i]
		if !match(q) || c.prog.Hide[q.ID] {
			continue
		}
		if card, ok := c.prog.Cards[q.ID]; ok {
			if !card.Due.After(now) {
				due = append(due, q.ID)
			} else {
				seen = append(seen, q.ID)
			}
		}
	}
	sort.Slice(seen, func(i, j int) bool { return c.score(seen[i]) < c.score(seen[j]) })
	ids := append(due, c.newIDs(match)...)
	ids = append(ids, seen...)
	if len(ids) > size {
		ids = ids[:size]
	}
	return shuffled(ids)
}

// score is a rough "how well do I know this" number, lower = weaker.
func (c *ctx) score(id string) float64 {
	card := c.prog.Cards[id]
	if card == nil || card.Seen == 0 {
		return 0.5
	}
	acc := float64(card.Correct) / float64(card.Seen)
	return acc + card.Interval/60 - float64(card.Lapses)*0.1
}

// hiddenIDs are the suspended questions that still exist in the bank, in bank
// order. Hidden ids whose question has since been removed are ignored.
func (c *ctx) hiddenIDs() []string {
	var ids []string
	for i := range c.bank.Questions {
		if id := c.bank.Questions[i].ID; c.prog.Hide[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

// weakIDs are the questions you've got wrong and not yet recovered (see
// store.Card.Weak), weakest first.
func (c *ctx) weakIDs(n int) []string {
	var ids []string
	for id, card := range c.prog.Cards {
		if card.Weak() && c.valid(id) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return c.score(ids[i]) < c.score(ids[j]) })
	if len(ids) > n {
		ids = ids[:n]
	}
	return shuffled(ids)
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
