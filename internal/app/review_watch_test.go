package app

import (
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/query"
)

func TestReviewWatch_AC8_レビュー中のCellを持つチケットがあるときだけ確かめてそのCellに印を付ける(t *testing.T) {
	checks := make(chan struct{}, 4)
	now := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	watch := newReviewWatch(func() ([]string, error) {
		checks <- struct{}{}
		return []string{"456"}, nil
	})
	watch.now = func() time.Time { return now }

	watch.mark([]query.TicketView{{Issue: "123", Cell: &query.CellView{Name: "123"}}, {Issue: "789"}})
	select {
	case <-checks:
		t.Fatal("checked without a Cell in review")
	case <-time.After(20 * time.Millisecond):
	}
	tickets := []query.TicketView{{Issue: "123", Cell: &query.CellView{Name: "123"}}, {Issue: "456", Cell: &query.CellView{Name: "456", PullRequests: []string{"1"}}}, {Issue: "789"}}
	watch.mark(tickets)
	<-checks
	waitFor(t, func() bool { return watch.mark(tickets)[1].Cell.NeedsDecision })
	if tickets[0].Cell.NeedsDecision {
		t.Fatal("cell 123 marked")
	}
	select {
	case <-checks:
		t.Fatal("checked again before the interval")
	case <-time.After(20 * time.Millisecond):
	}
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met")
		}
		time.Sleep(time.Millisecond)
	}
}
