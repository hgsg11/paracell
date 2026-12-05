package service

import (
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/template"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func groupOf(t *testing.T, ticketID string) cell.CellGroup {
	t.Helper()
	group, err := cell.NewCellGroup("g1", "1", "sample", "feat", template.Git, template.None, template.NoNotification, ticketID)
	if err != nil {
		t.Fatal(err)
	}
	return group
}

func TestEnsureCellCleanableServiceはチケットが終端かチケットがないCellだけを許す(t *testing.T) {
	for status, cleanable := range map[ticket.TicketStatus]bool{ticket.Waiting: false, ticket.Implementing: false, ticket.InReview: false, ticket.Merged: true, ticket.Excluded: true} {
		tickets := []ticket.DevelopmentTicket{{ID: "t1", Issue: "1", Status: status}}

		err := EnsureCellCleanableService(groupOf(t, "t1"), tickets)

		if (err == nil) != cleanable {
			t.Fatalf("%s: error = %v, want cleanable %v", status, err, cleanable)
		}
	}
	if err := EnsureCellCleanableService(groupOf(t, ""), nil); err != nil {
		t.Fatalf("cell without ticket: %v", err)
	}
	if err := EnsureCellCleanableService(groupOf(t, "missing"), nil); err != nil {
		t.Fatalf("cell whose ticket is gone: %v", err)
	}
}
