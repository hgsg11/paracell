package service

import (
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

func newTicketGroup(t *testing.T, id, issue, ticketID string) cell.CellGroup {
	t.Helper()
	group, err := cell.NewCellGroup(id, issue, "app", "feat", "git", "none", "none", ticketID)
	if err != nil {
		t.Fatal(err)
	}
	return group
}

func TestIsTicketStartedService_AC1_チケットのCellGroupがあるときだけ開始済みにする(t *testing.T) {
	groups := []cell.CellGroup{newTicketGroup(t, "g1", "1", "t1"), newTicketGroup(t, "g2", "fork", "")}

	started := IsTicketStartedService(ticket.DevelopmentTicket{ID: "t1", Issue: "1"}, groups)
	waiting := IsTicketStartedService(ticket.DevelopmentTicket{ID: "t2", Issue: "2"}, groups)

	if !started || waiting {
		t.Fatalf("started = %v, waiting = %v", started, waiting)
	}
}
