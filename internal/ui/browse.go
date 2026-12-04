package ui

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/azr4e1/hcstudy/internal/content"
)

// ---------------------------------------------------------------- topics

type topics struct {
	c *ctx
	l list
}

type topicPick struct {
	name    string
	chapter bool
}

func newTopics(c *ctx) *topics {
	t := &topics{c: c}
	t.refresh()
	return t
}

func (t *topics) refresh() {
	sel := t.l.cursor
	t.l.items = nil
	for _, name := range content.Topics {
		seen, total, acc := t.c.topicStats(func(q *content.Question) bool { return q.Topic == name })
		t.l.items = append(t.l.items, item{
			title: name,
			right: fmt.Sprintf("%3d/%-3d seen  %s right", seen, total, acc),
			data:  topicPick{name: name},
		})
	}
	for _, ch := range t.c.bank.Chapters() {
		ch := ch
		seen, total, acc := t.c.topicStats(func(q *content.Question) bool { return t.c.chapterOf(q) == ch })
		if total == 0 {
			continue
		}
		t.l.items = append(t.l.items, item{
			title: "HC: " + ch,
			right: fmt.Sprintf("%3d/%-3d seen  %s right", seen, total, acc),
			data:  topicPick{name: ch, chapter: true},
		})
	}
	t.l.cursor = min(sel, len(t.l.items)-1)
}

func (c *ctx) chapterOf(q *content.Question) string {
	if r := c.bank.RuleByID[q.Rule]; r != nil {
		return r.Chapter
	}
	return ""
}

// topicStats: questions seen, total, first-try-ish accuracy.
func (c *ctx) topicStats(match func(*content.Question) bool) (int, int, string) {
	seen, total, right, answers := 0, 0, 0, 0
	for i := range c.bank.Questions {
		q := &c.bank.Questions[i]
		if !match(q) || c.prog.Hide[q.ID] {
			continue
		}
		total++
		if card := c.prog.Cards[q.ID]; card != nil && card.Seen > 0 {
			seen++
			right += card.Correct
			answers += card.Seen
		}
	}
	return seen, total, pct(right, answers)
}

func (t *topics) Init() tea.Cmd { return nil }

func (t *topics) Update(msg tea.Msg) (screen, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return t, nil
	}
	if t.l.update(k, t.c.h-8) {
		return t, nil
	}
	switch k.String() {
	case "q", "esc", "h", "left":
		return t, pop
	case "enter", " ", "l", "right":
		it, ok := t.l.selected()
		if !ok {
			return t, nil
		}
		p := it.data.(topicPick)
		var match func(*content.Question) bool
		if p.chapter {
			match = func(q *content.Question) bool { return t.c.chapterOf(q) == p.name }
		} else {
			match = func(q *content.Question) bool { return q.Topic == p.name }
		}
		return t, push(newQuiz(t.c, p.name, t.c.topicSession(match, 20)))
	}
	return t, nil
}

func (t *topics) View() string {
	w := t.c.contentWidth()
	var b strings.Builder
	b.WriteString(header("Practise a topic", "20 questions per round", w) + "\n")
	b.WriteString(subtleStyle.Width(w).Render("Due and unseen questions first, then your weakest. Mixed daily review is still the main event.") + "\n\n")
	b.WriteString(t.l.view(w, max(3, t.c.h-10)) + "\n\n")
	b.WriteString(help("enter", "start", "q", "back"))
	return b.String()
}

// ---------------------------------------------------------------- chapters

type chapters struct {
	c *ctx
	l list
}

func newChapters(c *ctx) *chapters {
	ch := &chapters{c: c}
	ch.refresh()
	return ch
}

func (ch *chapters) refresh() {
	sel := ch.l.cursor
	ch.l.items = nil
	for _, name := range ch.c.bank.Chapters() {
		rules := ch.c.bank.RulesIn(name)
		read := 0
		for _, r := range rules {
			if ch.c.prog.ReadRules[r.ID] {
				read++
			}
		}
		ch.l.items = append(ch.l.items, item{title: name, right: fmt.Sprintf("%d/%d read", read, len(rules)), data: name})
	}
	ch.l.cursor = sel
}

func (ch *chapters) Init() tea.Cmd { return nil }

func (ch *chapters) Update(msg tea.Msg) (screen, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return ch, nil
	}
	if ch.l.update(k, ch.c.h-8) {
		return ch, nil
	}
	switch k.String() {
	case "q", "esc", "h", "left":
		return ch, pop
	case "/":
		return ch, push(newSearch(ch.c))
	case "enter", " ", "l", "right":
		if it, ok := ch.l.selected(); ok {
			name := it.data.(string)
			return ch, push(newRuleList(ch.c, name, ch.c.bank.RulesIn(name)))
		}
	}
	return ch, nil
}

func (ch *chapters) View() string {
	w := ch.c.contentWidth()
	var b strings.Builder
	b.WriteString(header("The Highway Code", "edition updated 10/04/2025", w) + "\n")
	b.WriteString(subtleStyle.Width(w).Render("Read a chapter, then practise it. Reading alone is the weakest way to learn, so always test yourself afterwards.") + "\n\n")
	b.WriteString(ch.l.view(w, max(3, ch.c.h-10)) + "\n\n")
	b.WriteString(help("enter", "open", "/", "search", "q", "back"))
	return b.String()
}

// ---------------------------------------------------------------- rule list

type ruleList struct {
	c     *ctx
	title string
	rules []*content.Rule
	l     list
}

func newRuleList(c *ctx, title string, rules []*content.Rule) *ruleList {
	rl := &ruleList{c: c, title: title, rules: rules}
	rl.refresh()
	return rl
}

func (rl *ruleList) refresh() {
	sel := rl.l.cursor
	rl.l.items = nil
	for _, r := range rl.rules {
		mark := "  "
		if rl.c.prog.ReadRules[r.ID] {
			mark = "✓ "
		}
		right := ""
		if n := len(rl.c.bank.ByRule[r.ID]); n > 0 {
			right = fmt.Sprintf("%d q", n)
		}
		title := r.Heading()
		if r.Section != "" && !strings.HasPrefix(r.ID, "A") {
			title += "  · " + r.Section
		}
		rl.l.items = append(rl.l.items, item{title: mark + title, right: right, data: r})
	}
	rl.l.cursor = min(sel, max(0, len(rl.l.items)-1))
}

func (rl *ruleList) Init() tea.Cmd { return nil }

func (rl *ruleList) Update(msg tea.Msg) (screen, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return rl, nil
	}
	if rl.l.update(k, rl.c.h-8) {
		return rl, nil
	}
	switch k.String() {
	case "q", "esc", "h", "left":
		return rl, pop
	case "m":
		if it, ok := rl.l.selected(); ok {
			rl.c.toggleRead(it.data.(*content.Rule))
			rl.refresh()
		}
		return rl, nil
	case "p":
		var ids []string
		for _, r := range rl.rules {
			ids = append(ids, rl.c.bank.ByRule[r.ID]...)
		}
		ids = shuffled(ids)
		if len(ids) > 25 {
			ids = ids[:25]
		}
		return rl, push(newQuiz(rl.c, rl.title, ids))
	case "enter", " ", "l", "right":
		if it, ok := rl.l.selected(); ok {
			v := newRuleView(rl.c, it.data.(*content.Rule))
			v.siblings, v.idx = rl.rules, rl.l.cursor
			return rl, push(v)
		}
	}
	return rl, nil
}

func (rl *ruleList) View() string {
	w := rl.c.contentWidth()
	var b strings.Builder
	b.WriteString(header(rl.title, fmt.Sprintf("%d rules", len(rl.rules)), w) + "\n\n")
	if len(rl.rules) == 0 {
		b.WriteString("No matches.\n\n")
	}
	b.WriteString(rl.l.view(w, max(3, rl.c.h-8)) + "\n\n")
	b.WriteString(help("enter", "read", "m", "mark read/unread", "p", "practise these rules", "q", "back"))
	return b.String()
}

// ---------------------------------------------------------------- rule view

type ruleView struct {
	c        *ctx
	r        *content.Rule
	vp       viewport.Model
	siblings []*content.Rule
	manual   bool // read state set by hand for this rule: don't auto-mark over it
	idx      int
}

func newRuleView(c *ctx, r *content.Rule) *ruleView {
	v := &ruleView{c: c, r: r}
	v.setRule(r)
	return v
}

// setRule shows a rule from the top. It does not mark it as read: that only
// happens once the end of the rule has been on screen (see markIfSeen).
func (v *ruleView) setRule(r *content.Rule) {
	v.r = r
	v.manual = false
	v.vp = viewport.Model{}
	v.layout()
}

// layout (re)builds the viewport for the current size, keeping the scroll
// position.
func (v *ruleView) layout() {
	w := v.c.contentWidth()
	off := v.vp.YOffset
	v.vp = viewport.New(w, max(3, v.c.h-9))
	text := strings.ReplaceAll(v.r.Text, "\n", "\n\n")
	text = highlightModals(text)
	v.vp.SetContent(wrap(text, w))
	v.vp.SetYOffset(off)
}

// markIfSeen marks the rule as read when its last line is on screen.
// A rule whose state the user has just set by hand with 'm' is left alone.
func (v *ruleView) markIfSeen() {
	if !v.manual && v.vp.AtBottom() {
		v.c.prog.ReadRules[v.r.ID] = true
	}
}

// toggleRead flips a rule between read and unread and saves the change.
func (c *ctx) toggleRead(r *content.Rule) {
	if c.prog.ReadRules[r.ID] {
		delete(c.prog.ReadRules, r.ID)
	} else {
		c.prog.ReadRules[r.ID] = true
	}
	c.save()
}

// highlightModals makes the legally binding words stand out.
var reModal = regexp.MustCompile(`\b(MUST NOT|MUST|DO NOT)\b`)

func highlightModals(s string) string {
	return reModal.ReplaceAllStringFunc(s, func(m string) string { return badStyle.Render(m) })
}

func (v *ruleView) Init() tea.Cmd { return nil }

func (v *ruleView) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		v.layout()
		return v, nil
	case tea.KeyMsg:
		// Any key pressed while the end of the rule is on screen counts as
		// having read it: that covers short rules that fit entirely (read
		// once the user moves on) and long ones scrolled to the bottom.
		if m.String() == "m" {
			v.c.toggleRead(v.r)
			v.manual = true
			return v, nil
		}
		v.markIfSeen()
		switch m.String() {
		case "q", "esc", "h", "left":
			return v, pop
		case "n", "right", "l":
			if v.siblings != nil && v.idx+1 < len(v.siblings) {
				v.idx++
				v.setRule(v.siblings[v.idx])
			}
			return v, nil
		case "N", "p":
			if v.siblings != nil && v.idx > 0 {
				v.idx--
				v.setRule(v.siblings[v.idx])
			}
			return v, nil
		case "t":
			if ids := v.c.bank.ByRule[v.r.ID]; len(ids) > 0 {
				return v, push(newQuiz(v.c, v.r.Label(), shuffled(ids)))
			}
			return v, nil
		}
	}
	var cmd tea.Cmd
	v.vp, cmd = v.vp.Update(msg)
	if _, ok := msg.(tea.KeyMsg); ok {
		v.markIfSeen() // this key may have scrolled to the end
	}
	return v, cmd
}

// chapterPos is the 1-based position of a rule within its chapter and the
// number of rules in that chapter, however the rule was reached.
func (c *ctx) chapterPos(r *content.Rule) (int, int) {
	rules := c.bank.RulesIn(r.Chapter)
	for i, x := range rules {
		if x.ID == r.ID {
			return i + 1, len(rules)
		}
	}
	return 0, len(rules)
}

func (v *ruleView) View() string {
	w := v.c.contentWidth()
	var b strings.Builder
	where := v.r.Chapter
	if v.r.Section != "" {
		where += " › " + v.r.Section
	}
	b.WriteString(header(v.r.Heading(), "", w) + "\n")
	// chapter (and section) on the left, position within the chapter on the right
	pos := ""
	if i, n := v.c.chapterPos(v.r); n > 0 {
		pos = fmt.Sprintf("%d/%d", i, n)
	}
	if v.c.prog.ReadRules[v.r.ID] {
		pos = "✓ read  " + pos
	}
	left := subtleStyle.Render(truncateTo(where, max(1, w-lipgloss.Width(pos)-2)))
	gap := max(1, w-lipgloss.Width(left)-lipgloss.Width(pos))
	b.WriteString(left + strings.Repeat(" ", gap) + selStyle.Render(pos) + "\n\n")
	b.WriteString(v.vp.View() + "\n\n")
	keys := []string{"↑↓", "scroll"}
	if v.siblings != nil {
		keys = append(keys, "n/p", "next/prev rule")
	}
	if n := len(v.c.bank.ByRule[v.r.ID]); n > 0 {
		keys = append(keys, "t", fmt.Sprintf("test me (%d q)", n))
	}
	keys = append(keys, "m", "mark read/unread", "q", "back")
	if v.vp.TotalLineCount() > v.vp.Height {
		keys = append(keys, fmt.Sprintf("%d%%", int(v.vp.ScrollPercent()*100)), "")
	}
	b.WriteString(help(keys...))
	return b.String()
}

// ---------------------------------------------------------------- search

type search struct {
	c   *ctx
	in  textinput.Model
	res *ruleList
}

func newSearch(c *ctx) *search {
	in := textinput.New()
	in.Placeholder = "e.g. fog lights, tow, zebra, stopping distance"
	in.Prompt = "/ "
	in.Focus()
	return &search{c: c, in: in}
}

func (s *search) Init() tea.Cmd { return textinput.Blink }

func (s *search) Update(msg tea.Msg) (screen, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "esc":
			return s, pop
		case "enter":
			q := strings.TrimSpace(s.in.Value())
			if q == "" {
				return s, nil
			}
			return s, push(newRuleList(s.c, "Search: "+q, s.c.bank.Search(q)))
		}
	}
	var cmd tea.Cmd
	s.in, cmd = s.in.Update(msg)
	return s, cmd
}

func (s *search) View() string {
	w := s.c.contentWidth()
	var b strings.Builder
	b.WriteString(header("Search the Highway Code", "", w) + "\n\n")
	b.WriteString(s.in.View() + "\n\n")
	b.WriteString(help("enter", "search", "esc", "back"))
	return b.String()
}
