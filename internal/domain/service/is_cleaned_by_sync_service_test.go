package service

import (
	"testing"

	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func TestIsCleanedBySyncServiceはチケットがマージ済みのCellだけを対象にする(t *testing.T) {
	for status, want := range map[ticket.TicketStatus]bool{ticket.Waiting: false, ticket.Implementing: false, ticket.InReview: false, ticket.Merged: true, ticket.Excluded: false} {
		tickets := []ticket.DevelopmentTicket{{ID: "t1", Issue: "1", Status: status}}

		got := IsCleanedBySyncService(groupOf(t, "t1"), tickets)

		if got != want {
			t.Fatalf("%s: IsCleanedBySyncService = %v, want %v", status, got, want)
		}
	}
	if IsCleanedBySyncService(groupOf(t, ""), nil) {
		t.Fatal("cell without ticket is cleaned by sync")
	}
}
