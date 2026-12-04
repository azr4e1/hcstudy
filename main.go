// hcstudy: a terminal app for learning the UK Highway Code for the theory test.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/azr4e1/hcstudy/internal/content"
	"github.com/azr4e1/hcstudy/internal/store"
	"github.com/azr4e1/hcstudy/internal/ui"
)

func main() {
	exam := flag.String("exam", "", "your theory test date (YYYY-MM-DD); caps review gaps so everything is revised in time. Use 'none' to clear")
	newPerDay := flag.Int("new", 0, "new questions introduced per day (default 20)")
	data := flag.String("data", store.DefaultPath(), "progress file")
	stats := flag.Bool("stats", false, "print a one-line summary and exit")
	flag.Parse()

	bank, err := content.Load()
	if err != nil {
		fail(err)
	}
	prog, err := store.Load(*data)
	if err != nil {
		fail(fmt.Errorf("loading progress from %s: %w", *data, err))
	}
	if *exam != "" {
		if *exam == "none" {
			prog.ExamDate = ""
		} else if _, err := time.Parse("2006-01-02", *exam); err != nil {
			fail(fmt.Errorf("--exam must look like 2027-01-31"))
		} else {
			prog.ExamDate = *exam
			if d, ok := prog.DaysToExam(time.Now()); ok && d < 0 {
				fmt.Fprintf(os.Stderr, "hcstudy: warning: exam date %s is in the past; it will not affect scheduling (use --exam none to clear it)\n", *exam)
			}
		}
	}
	if *newPerDay > 0 {
		prog.NewPerDay = *newPerDay
	}
	if *stats {
		due := len(prog.DueIDs(time.Now(), func(id string) bool { _, ok := bank.ByID[id]; return ok }))
		fmt.Printf("%d questions · %d studied · %d due · streak %d day(s)\n", len(bank.Questions), len(prog.Cards), due, prog.Streak(time.Now()))
		_ = prog.Save()
		return
	}
	if err := ui.Run(bank, prog); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "hcstudy:", err)
	os.Exit(1)
}
