package service

import (
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

func TestEnsureTicketUniqueServiceは同じissueか同じCell名のチケットを拒否する(t *testing.T) {
	tickets := []ticket.DevelopmentTicket{
		{ID: "t1", Issue: "1"},
		{ID: "t2", Issue: "a/b"},
	}

	sameIssue := EnsureTicketUniqueService(tickets, "1")
	sameName := EnsureTicketUniqueService(tickets, "a-b")
	other := EnsureTicketUniqueService(tickets, "5")

	if sameIssue == nil || sameName == nil {
		t.Fatalf("same issue = %v, same name = %v", sameIssue, sameName)
	}
	if other != nil {
		t.Fatalf("new issue rejected: %v", other)
	}
}
