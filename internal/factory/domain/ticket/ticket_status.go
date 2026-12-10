package ticket

import "fmt"

type TicketStatus string

const (
	StatusQueued       TicketStatus = "Queued"
	StatusImplementing TicketStatus = "Implementing"
	StatusInReview     TicketStatus = "InReview"
	StatusNeedsHuman   TicketStatus = "NeedsHuman"
	StatusDone         TicketStatus = "Done"
	StatusAbandoned    TicketStatus = "Abandoned"
	StatusDropped      TicketStatus = "Dropped"
)

func NewTicketStatus(value string) (TicketStatus, error) {
	switch status := TicketStatus(value); status {
	case StatusQueued, StatusImplementing, StatusInReview, StatusNeedsHuman, StatusDone, StatusAbandoned, StatusDropped:
		return status, nil
	default:
		return "", fmt.Errorf("unknown ticket status %q", value)
	}
}

func (s TicketStatus) IsFinal() bool {
	return s == StatusDone || s == StatusAbandoned || s == StatusDropped
}
