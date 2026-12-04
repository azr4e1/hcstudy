package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	cAccent = lipgloss.AdaptiveColor{Light: "#1d4ed8", Dark: "#7aa2f7"}
	cGood   = lipgloss.AdaptiveColor{Light: "#15803d", Dark: "#9ece6a"}
	cBad    = lipgloss.AdaptiveColor{Light: "#b91c1c", Dark: "#f7768e"}
	cWarn   = lipgloss.AdaptiveColor{Light: "#b45309", Dark: "#e0af68"}
	cDim    = lipgloss.AdaptiveColor{Light: "#6b7280", Dark: "#737aa2"}
	cText   = lipgloss.AdaptiveColor{Light: "#111827", Dark: "#c0caf5"}

	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	subtleStyle = lipgloss.NewStyle().Foreground(cDim)
	goodStyle   = lipgloss.NewStyle().Foreground(cGood).Bold(true)
	badStyle    = lipgloss.NewStyle().Foreground(cBad).Bold(true)
	warnStyle   = lipgloss.NewStyle().Foreground(cWarn).Bold(true)
	errStyle    = lipgloss.NewStyle().Foreground(cBad)
	textStyle   = lipgloss.NewStyle().Foreground(cText)
	selStyle    = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	keyStyle    = lipgloss.NewStyle().Foreground(cAccent)
	boxStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cDim).Padding(0, 1)
)

// help renders a footer like "enter select · q back".
func help(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, keyStyle.Render(pairs[i])+" "+subtleStyle.Render(pairs[i+1]))
	}
	return strings.Join(parts, subtleStyle.Render(" · "))
}

// bar draws a fixed-width progress bar.
func bar(frac float64, width int, color lipgloss.TerminalColor) string {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	if width < 0 {
		width = 0
	}
	full := int(frac*float64(width) + 0.5)
	return lipgloss.NewStyle().Foreground(color).Render(strings.Repeat("█", full)) +
		subtleStyle.Render(strings.Repeat("░", width-full))
}

func pct(a, b int) string {
	if b == 0 {
		return "  –"
	}
	return fmt.Sprintf("%3d%%", a*100/b)
}

func wrap(s string, w int) string {
	return lipgloss.NewStyle().Width(w).Render(s)
}

func header(title, right string, w int) string {
	l := titleStyle.Render(title)
	r := subtleStyle.Render(right)
	gap := w - lipgloss.Width(l) - lipgloss.Width(r)
	if gap < 1 {
		gap = 1
	}
	return l + strings.Repeat(" ", gap) + r
}
