package ticket

import "fmt"

type TicketStatus string

const (
	Waiting      TicketStatus = "waiting"
	Implementing TicketStatus = "implementing"
	InReview     TicketStatus = "in_review"
	Merged       TicketStatus = "merged"
	Excluded     TicketStatus = "excluded"
)

func NewTicketStatus(value string) (TicketStatus, error) {
	status := TicketStatus(value)
	switch status {
	case Waiting, Implementing, InReview, Merged, Excluded:
		return status, nil
	default:
		return status, fmt.Errorf("unsupported ticket status %q", value)
	}
}

func (s TicketStatus) IsTerminal() bool {
	return s == Merged || s == Excluded
}

func (s TicketStatus) transitionTo(next TicketStatus) (TicketStatus, error) {
	allowed := false
	switch s {
	case Waiting:
		allowed = next == Implementing || next == Excluded
	case Implementing:
		allowed = next == InReview || next == Merged || next == Excluded
	case InReview:
		allowed = next == Implementing || next == Merged || next == Excluded
	}
	if !allowed {
		return s, fmt.Errorf("ticket cannot move from %s to %s", s, next)
	}
	return next, nil
}
