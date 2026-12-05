package view

import (
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/query"
)

func TestModel_AC8_レビュー中のチケットの行にPR番号と判断待ちの印を出す(t *testing.T) {
	inReview := implementingTicketRow("123", "default")
	inReview.Status, inReview.Cell.PullRequests = "in_review", []string{"180"}
	undecided := implementingTicketRow("456", "default")
	undecided.Status, undecided.Cell.PullRequests, undecided.Cell.NeedsDecision = "in_review", []string{"181", "182"}, true
	model := NewModel([]query.TicketView{inReview, undecided}, []string{"default"})

	view := stripANSI(model.View())
	if !strings.Contains(view, " #180") || !strings.Contains(view, " !#181,#182") {
		t.Fatalf("view = %q", view)
	}
	if strings.Contains(view, "choose merged or abandon") {
		t.Fatalf("hint shown for a decided cell: %q", view)
	}
	model.Selected = 1
	if view := stripANSI(model.View()); !strings.Contains(view, "! 456: PRs are partly merged and partly closed; choose merged or abandon") {
		t.Fatalf("view = %q", view)
	}
}
