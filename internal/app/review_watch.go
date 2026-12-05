package app

import (
	"sync"
	"time"

	"github.com/hgsg11/paracell/internal/query"
)

// reviewCheckInterval is how often the TUI asks the review provider about the
// Cells in review. The Cell list itself refreshes much more often.
const reviewCheckInterval = 45 * time.Second

// reviewWatch keeps the Cells that need a merged-or-abandoned decision, checked
// in the background so the TUI never waits for the provider.
type reviewWatch struct {
	check func() ([]string, error)
	now   func() time.Time

	mu        sync.Mutex
	undecided map[string]bool
	checked   time.Time
	running   bool
}

func newReviewWatch(check func() ([]string, error)) *reviewWatch {
	return &reviewWatch{check: check, now: time.Now}
}

func (w *reviewWatch) mark(tickets []query.TicketView) []query.TicketView {
	w.mu.Lock()
	defer w.mu.Unlock()
	inReview := false
	for _, row := range tickets {
		inReview = inReview || (row.Cell != nil && len(row.Cell.PullRequests) > 0)
	}
	if inReview && !w.running && (w.checked.IsZero() || w.now().Sub(w.checked) >= reviewCheckInterval) {
		w.running = true
		go w.refresh()
	}
	for _, row := range tickets {
		if row.Cell != nil {
			row.Cell.NeedsDecision = w.undecided[row.Cell.Name]
		}
	}
	return tickets
}

func (w *reviewWatch) refresh() {
	names, err := w.check()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.running = false
	w.checked = w.now()
	// A failed check still reports the Cells it could read.
	_ = err
	w.undecided = make(map[string]bool, len(names))
	for _, name := range names {
		w.undecided[name] = true
	}
}
