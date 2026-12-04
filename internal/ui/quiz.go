package ui

import (
	"fmt"
	"math/rand"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/azr4e1/hcstudy/internal/content"
	"github.com/azr4e1/hcstudy/internal/store"
)

// quiz runs a session of questions with immediate feedback. Every answer is
// fed to the spaced-repetition scheduler. Wrong answers come back a few cards
// later in the same session until you get them right (a "learning step").
type quiz struct {
	c        *ctx
	title    string
	queue    []string
	pos      int
	total    int // distinct questions in session
	done     map[string]bool
	right    int
	wrong    int
	firstTry map[string]bool

	// current card
	q        *content.Question
	order    []int // shuffled option order
	choice   int   // index into order, -1 = unanswered
	answered bool
	correct  bool
	finished bool
	missed   []string
}

func newQuiz(c *ctx, title string, ids []string) *quiz {
	z := &quiz{c: c, title: title, queue: ids, total: len(ids), done: map[string]bool{}, firstTry: map[string]bool{}}
	z.load()
	return z
}

func (z *quiz) Init() tea.Cmd { return nil }

func (z *quiz) load() {
	// skip questions removed from the bank since last run, and suspended ones
	for z.pos < len(z.queue) {
		id := z.queue[z.pos]
		if z.c.bank.ByID[id] != nil && !z.c.prog.Hide[id] {
			break
		}
		z.pos++
	}
	if z.pos >= len(z.queue) {
		z.q = nil
		z.finished = true
		z.c.save()
		return
	}
	z.q = z.c.bank.ByID[z.queue[z.pos]]
	z.order = rand.Perm(len(z.q.Options))
	z.choice = -1
	z.answered = false
}

func (z *quiz) answer(i int) {
	if i < 0 || i >= len(z.order) {
		return
	}
	z.choice = i
	z.answered = true
	z.correct = z.order[i] == z.q.Answer
	id := z.q.ID
	if _, seen := z.firstTry[id]; !seen {
		z.firstTry[id] = z.correct
		if z.correct {
			z.right++
		} else {
			z.wrong++
			z.missed = append(z.missed, id)
		}
	}
	if !z.correct {
		z.c.prog.Review(id, store.Again, z.c.now())
		// re-ask a few cards later
		at := min(len(z.queue), z.pos+4)
		z.queue = append(z.queue[:at], append([]string{id}, z.queue[at:]...)...)
	}
}

func (z *quiz) next(g store.Grade) {
	if z.correct {
		// a card you missed earlier in this session only counts as Hard
		if !z.firstTry[z.q.ID] && g > store.Hard {
			g = store.Hard
		}
		z.c.prog.Review(z.q.ID, g, z.c.now())
	}
	z.pos++
	if z.pos%5 == 0 {
		z.c.save()
	}
	z.load()
}

// suspend hides the current question and drops it from the rest of the
// session: after a wrong answer it has already been queued to come back.
func (z *quiz) suspend() {
	id := z.q.ID
	z.c.prog.Hide[id] = true
	z.queue = append(z.queue[:z.pos+1:z.pos+1], without(z.queue[z.pos+1:], id)...)
	z.missed = without(z.missed, id)
	z.pos++
	z.c.save()
	z.load()
}

// without returns a copy of ids with every occurrence of id removed.
func without(ids []string, id string) []string {
	out := make([]string, 0, len(ids))
	for _, x := range ids {
		if x != id {
			out = append(out, x)
		}
	}
	return out
}

func (z *quiz) Update(msg tea.Msg) (screen, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return z, nil
	}
	if z.finished {
		switch k.String() {
		case "m":
			if len(z.missed) > 0 {
				return z, replace(newQuiz(z.c, z.title+" · missed", shuffled(z.missed)))
			}
		case "q", "esc", "enter":
			return z, pop
		}
		return z, nil
	}
	switch k.String() {
	case "esc", "q":
		z.c.save()
		return z, pop
	case "r":
		if r := z.c.bank.RuleByID[z.q.Rule]; r != nil && (z.answered) {
			return z, push(newRuleView(z.c, r))
		}
	case "x":
		if z.answered {
			// suspend a question you consider broken or irrelevant
			z.suspend()
			return z, nil
		}
	}
	if !z.answered {
		switch k.String() {
		case "1", "a":
			z.answer(0)
		case "2", "b":
			z.answer(1)
		case "3", "c":
			z.answer(2)
		case "4", "d":
			z.answer(3)
		case "up", "k":
			z.choice = max(-1, z.choice-1)
			if z.choice < 0 {
				z.choice = len(z.order) - 1
			}
		case "down", "j":
			z.choice = (z.choice + 1) % len(z.order)
		case "enter", " ":
			if z.choice >= 0 {
				z.answer(z.choice)
			}
		}
		return z, nil
	}
	if z.correct {
		switch k.String() {
		case "h":
			z.next(store.Hard)
		case "e":
			z.next(store.Easy)
		case "enter", " ", "g":
			z.next(store.Good)
		}
	} else {
		switch k.String() {
		case "enter", " ":
			z.next(store.Again)
		}
	}
	return z, nil
}

func (z *quiz) View() string {
	w := z.c.contentWidth()
	if z.finished {
		return z.summary(w)
	}
	var b strings.Builder
	doneCount := len(z.firstTry) // distinct questions attempted
	b.WriteString(header(z.title, fmt.Sprintf("%d/%d  ✓%d ✗%d", min(doneCount+boolInt(!z.attempted()), z.total), z.total, z.right, z.wrong), w))
	b.WriteString("\n")
	b.WriteString(bar(float64(doneCount)/float64(max(1, z.total)), w, cAccent))
	b.WriteString("\n\n")

	meta := z.q.Topic
	if r := z.c.bank.RuleByID[z.q.Rule]; r != nil {
		meta += " · " + r.Label()
	}
	if z.attempted() && !z.answered {
		meta += " · " + warnStyle.Render("again")
	}
	b.WriteString(subtleStyle.Render(meta) + "\n\n")
	b.WriteString(textStyle.Bold(true).Width(w).Render(z.q.Q))
	b.WriteString("\n\n")

	letters := "ABCD"
	for i, oi := range z.order {
		opt := z.q.Options[oi]
		label := fmt.Sprintf("%c  %s", letters[i], opt)
		st := textStyle
		mark := "  "
		if z.answered {
			switch {
			case oi == z.q.Answer:
				st = goodStyle
				mark = goodStyle.Render("✓ ")
			case i == z.choice:
				st = badStyle
				mark = badStyle.Render("✗ ")
			default:
				st = subtleStyle
			}
		} else if i == z.choice {
			st = selStyle
			mark = selStyle.Render("▸ ")
		}
		b.WriteString(mark + st.Width(w-2).Render(label) + "\n")
	}
	b.WriteString("\n")

	if z.answered {
		var verdict string
		if z.correct {
			verdict = goodStyle.Render("Correct!")
		} else {
			verdict = badStyle.Render("Not quite.") + subtleStyle.Render(" It'll come back in a moment.")
		}
		b.WriteString(verdict + "\n")
		b.WriteString(boxStyle.Width(w-2).Render(z.q.Explain) + "\n\n")
		if z.correct {
			b.WriteString(help("enter", "good", "h", "hard (was unsure)", "e", "easy", "r", "read rule", "x", "suspend", "q", "quit"))
		} else {
			b.WriteString(help("enter", "continue", "r", "read rule", "x", "suspend", "q", "quit"))
		}
	} else {
		b.WriteString(subtleStyle.Width(w).Render("Recall the answer in your head first, then pick it.") + "\n")
		b.WriteString(help("1-4/a-d", "answer", "↑↓ enter", "choose", "q", "quit"))
	}
	return b.String()
}

func (z *quiz) attempted() bool {
	_, ok := z.firstTry[z.q.ID]
	return ok
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (z *quiz) summary(w int) string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(z.title+" · session complete") + "\n\n")
	n := z.right + z.wrong
	if n == 0 {
		b.WriteString("Nothing to study here right now. 🎉\n\n")
		b.WriteString(help("enter", "back"))
		return b.String()
	}
	b.WriteString(fmt.Sprintf("First-try score: %s / %d  %s\n", goodStyle.Render(fmt.Sprint(z.right)), n, pct(z.right, n)))
	b.WriteString(bar(float64(z.right)/float64(n), min(40, w), cGood) + "\n\n")
	if z.wrong > 0 {
		b.WriteString(warnStyle.Render("Missed on first try:") + "\n")
		for _, id := range z.missed {
			q := z.c.bank.ByID[id]
			if q == nil {
				continue
			}
			b.WriteString(subtleStyle.Render("• ") + lipgloss.NewStyle().Width(w-2).Render(firstLine(q.Q)) + "\n")
		}
		b.WriteString("\nThese are now scheduled for tomorrow's review.\n\n")
		b.WriteString(help("m", "drill the missed ones again", "enter", "back"))
	} else {
		b.WriteString("Perfect run. The scheduler will space these out further.\n\n")
		b.WriteString(help("enter", "back"))
	}
	return b.String()
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " " + strings.ReplaceAll(s[i+1:], "\n", " ")
	}
	return s
}

func shuffled(ids []string) []string {
	out := append([]string(nil), ids...)
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}
