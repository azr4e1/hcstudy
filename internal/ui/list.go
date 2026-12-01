package ui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type item struct {
	title string
	right string // right-aligned detail
	data  any
}

// list is a minimal scrolling selection list.
type list struct {
	items  []item
	cursor int
	offset int
}

func (l *list) selected() (item, bool) {
	if len(l.items) == 0 {
		return item{}, false
	}
	return l.items[l.cursor], true
}

// update handles navigation keys; it reports whether the key was used.
func (l *list) update(msg tea.KeyMsg, height int) bool {
	n := len(l.items)
	if n == 0 {
		return false
	}
	switch msg.String() {
	case "up", "k":
		l.cursor = (l.cursor - 1 + n) % n
	case "down", "j":
		l.cursor = (l.cursor + 1) % n
	case "pgup", "ctrl+u":
		l.cursor = max(0, l.cursor-height)
	case "pgdown", "ctrl+d":
		l.cursor = min(n-1, l.cursor+height)
	case "home", "g":
		l.cursor = 0
	case "end", "G":
		l.cursor = n - 1
	default:
		return false
	}
	return true
}

func (l *list) view(width, height int) string {
	if height < 1 {
		height = 1
	}
	if l.cursor < l.offset {
		l.offset = l.cursor
	}
	if l.cursor >= l.offset+height {
		l.offset = l.cursor - height + 1
	}
	var b strings.Builder
	end := min(len(l.items), l.offset+height)
	for i := l.offset; i < end; i++ {
		it := l.items[i]
		prefix := "  "
		st := textStyle
		if i == l.cursor {
			prefix = selStyle.Render("▸ ")
			st = selStyle
		}
		right := subtleStyle.Render(it.right)
		avail := width - 2 - lipgloss.Width(right) - 1
		title := it.title
		if lipgloss.Width(title) > avail && avail > 1 {
			title = truncate(title, avail)
		}
		gap := width - 2 - lipgloss.Width(title) - lipgloss.Width(right)
		if gap < 1 {
			gap = 1
		}
		b.WriteString(prefix + st.Render(title) + strings.Repeat(" ", gap) + right)
		if i < end-1 {
			b.WriteByte('\n')
		}
	}
	if len(l.items) > height {
		b.WriteString("\n" + subtleStyle.Render(strings.Repeat(" ", 2)+
			"↑↓ "+itoa(l.cursor+1)+"/"+itoa(len(l.items))))
	}
	return b.String()
}

func truncate(s string, w int) string {
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r)) > w-1 {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func itoa(i int) string { return strconv.Itoa(i) }
