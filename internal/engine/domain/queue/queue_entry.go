package queue

import (
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain"
)

type QueueEntry struct {
	ID       string
	TicketID string
	Request  ForkRequest
	Version  uint64
}

func NewQueueEntry(id, ticketID string, request ForkRequest) (QueueEntry, error) {
	if id == "" || ticketID == "" {
		return QueueEntry{}, fmt.Errorf("queue entry id and ticket are required")
	}
	return QueueEntry{ID: id, TicketID: ticketID, Request: request}, nil
}

func FindTicketEntry(entries []QueueEntry, ticketID string) (QueueEntry, error) {
	for _, entry := range entries {
		if entry.TicketID == ticketID {
			return entry, nil
		}
	}
	return QueueEntry{}, fmt.Errorf("queue entry of ticket %q: %w", ticketID, domain.ErrNotFound)
}

func WithoutTicketEntry(entries []QueueEntry, ticketID string) []QueueEntry {
	kept := make([]QueueEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.TicketID != ticketID {
			kept = append(kept, entry)
		}
	}
	return kept
}
