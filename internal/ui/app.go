// Package ui is the Bubble Tea front-end.
package ui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/azr4e1/hcstudy/internal/content"
	"github.com/azr4e1/hcstudy/internal/store"
)

// ctx is shared by every screen.
type ctx struct {
	bank *content.Bank
	prog *store.Progress
	w, h int
	now  func() time.Time
	err  error // last save error, shown in the footer
}

func (c *ctx) save() {
	c.err = c.prog.Save()
}

// contentWidth is the width screens should lay text out in.
func (c *ctx) contentWidth() int {
	w := c.w - 4
	if w > 100 {
		w = 100
	}
	if w < 20 {
		w = 20
	}
	return w
}

type screen interface {
	Init() tea.Cmd
	Update(tea.Msg) (screen, tea.Cmd)
	View() string
}

// Navigation messages.
type pushMsg struct{ s screen }
type popMsg struct{}
type replaceMsg struct{ s screen }

func push(s screen) tea.Cmd    { return func() tea.Msg { return pushMsg{s} } }
func pop() tea.Msg             { return popMsg{} }
func replace(s screen) tea.Cmd { return func() tea.Msg { return replaceMsg{s} } }

type app struct {
	c     *ctx
	stack []screen
}

func Run(bank *content.Bank, prog *store.Progress) error {
	c := &ctx{bank: bank, prog: prog, w: 80, h: 24, now: time.Now}
	a := &app{c: c}
	a.stack = []screen{newMenu(c)}
	_, err := tea.NewProgram(a, tea.WithAltScreen()).Run()
	if err == nil {
		err = prog.Save()
	}
	return err
}

func (a *app) Init() tea.Cmd { return a.top().Init() }

func (a *app) top() screen { return a.stack[len(a.stack)-1] }

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.c.w, a.c.h = m.Width, m.Height
		// every screen in the stack lays itself out again, not only the top
		// one, so nothing underneath is left with a stale size
		var cmds []tea.Cmd
		for i, s := range a.stack {
			ns, cmd := s.Update(msg)
			a.stack[i] = ns
			cmds = append(cmds, cmd)
		}
		return a, tea.Batch(cmds...)
	case tea.KeyMsg:
		if m.String() == "ctrl+c" {
			a.c.save()
			return a, tea.Quit
		}
	case pushMsg:
		a.stack = append(a.stack, m.s)
		return a, m.s.Init()
	case replaceMsg:
		a.stack[len(a.stack)-1] = m.s
		return a, m.s.Init()
	case popMsg:
		if len(a.stack) == 1 {
			a.c.save()
			return a, tea.Quit
		}
		a.stack = a.stack[:len(a.stack)-1]
		// let the revealed screen refresh (counts may have changed)
		if r, ok := a.top().(interface{ refresh() }); ok {
			r.refresh()
		}
		return a, nil
	}
	s, cmd := a.top().Update(msg)
	a.stack[len(a.stack)-1] = s
	return a, cmd
}

func (a *app) View() string {
	body := a.top().View()
	footer := ""
	if a.c.err != nil {
		footer = errStyle.Render(fmt.Sprintf("could not save progress: %v", a.c.err))
	}
	page := lipgloss.JoinVertical(lipgloss.Left, body, footer)
	return lipgloss.NewStyle().Padding(1, 2).Render(page)
}
