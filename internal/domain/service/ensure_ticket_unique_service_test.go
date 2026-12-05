package service

import (
	"testing"

	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func TestEnsureTicketUniqueServiceは同じissueか同じCell名の終わっていないチケットを拒否する(t *testing.T) {
	tickets := []ticket.DevelopmentTicket{
		{ID: "t1", Issue: "1", Status: ticket.Implementing},
		{ID: "t2", Issue: "a/b", Status: ticket.Waiting},
		{ID: "t3", Issue: "3", Status: ticket.Merged},
		{ID: "t4", Issue: "4", Status: ticket.Excluded},
	}

	sameIssue := EnsureTicketUniqueService(tickets, "1")
	sameName := EnsureTicketUniqueService(tickets, "a-b")
	merged := EnsureTicketUniqueService(tickets, "3")
	excluded := EnsureTicketUniqueService(tickets, "4")
	other := EnsureTicketUniqueService(tickets, "5")

	if sameIssue == nil || sameName == nil {
		t.Fatalf("same issue = %v, same name = %v", sameIssue, sameName)
	}
	if merged != nil || excluded != nil || other != nil {
		t.Fatalf("finished or new issue rejected: %v, %v, %v", merged, excluded, other)
	}
}
