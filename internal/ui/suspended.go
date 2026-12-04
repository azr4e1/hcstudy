package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// suspended lists the questions hidden with 'x' during a quiz and lets the
// user bring them back.
type suspended struct {
	c *ctx
	l list
}

func newSuspended(c *ctx) *suspended {
	s := &suspended{c: c}
	s.refresh()
	return s
}

func (s *suspended) refresh() {
	sel := s.l.cursor
	s.l.items = nil
	topicW := max(8, min(30, s.c.contentWidth()/3))
	for _, id := range s.c.hiddenIDs() {
		q := s.c.bank.ByID[id]
		if q == nil {
			continue
		}
		s.l.items = append(s.l.items, item{title: firstLine(q.Q), right: truncateTo(q.Topic, topicW), data: id})
	}
	s.l.cursor = max(0, min(sel, len(s.l.items)-1))
}

func (s *suspended) Init() tea.Cmd { return nil }

func (s *suspended) Update(msg tea.Msg) (screen, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		if _, ok := msg.(tea.WindowSizeMsg); ok {
			s.refresh()
		}
		return s, nil
	}
	// 'u' and 'U' act on the list, so check them before list navigation
	switch k.String() {
	case "q", "esc", "h", "left":
		return s, pop
	case "enter", "u":
		if it, ok := s.l.selected(); ok {
			delete(s.c.prog.Hide, it.data.(string))
			s.c.save()
			s.refresh()
		}
		return s, nil
	case "U":
		// everything comes back, including ids no longer in the bank
		if len(s.c.prog.Hide) > 0 {
			for id := range s.c.prog.Hide {
				delete(s.c.prog.Hide, id)
			}
			s.c.save()
			s.refresh()
		}
		return s, nil
	}
	s.l.update(k, s.c.h-8)
	return s, nil
}

func (s *suspended) View() string {
	w := s.c.contentWidth()
	var b strings.Builder
	b.WriteString(header("Suspended questions", fmt.Sprintf("%d suspended", len(s.l.items)), w) + "\n")
	b.WriteString(subtleStyle.Width(w).Render("Questions you hid with x. They are left out of reviews, practice and progress counts until you bring them back.") + "\n\n")
	if len(s.l.items) == 0 {
		b.WriteString("No suspended questions.\n\n")
		b.WriteString(help("q", "back"))
		return b.String()
	}
	b.WriteString(s.l.view(w, max(3, s.c.h-10)) + "\n\n")
	b.WriteString(help("enter/u", "unsuspend", "U", "unsuspend all", "q", "back"))
	return b.String()
}
