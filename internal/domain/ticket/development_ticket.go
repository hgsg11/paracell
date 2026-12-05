package ticket

import (
	"fmt"
	"strings"
	"unicode"
)

type DevelopmentTicket struct {
	ID      string
	Issue   string
	Title   string
	Status  TicketStatus
	Version uint64
}

func NewDevelopmentTicket(id, issue, title string) (DevelopmentTicket, error) {
	if id == "" || issue == "" {
		return DevelopmentTicket{}, fmt.Errorf("ticket id and issue are required")
	}
	normalized := strings.Join(strings.FieldsFunc(title, unicode.IsSpace), " ")
	if normalized == "" {
		return DevelopmentTicket{}, fmt.Errorf("ticket title for issue %q must not be empty", issue)
	}
	if strings.ContainsFunc(normalized, isUnprintable) {
		return DevelopmentTicket{}, fmt.Errorf("ticket title for issue %q must not contain control or format characters", issue)
	}
	return DevelopmentTicket{ID: id, Issue: issue, Title: normalized, Status: Waiting}, nil
}

func (t *DevelopmentTicket) Implementing() error {
	return t.moveTo(Implementing)
}

func (t *DevelopmentTicket) InReview() error {
	return t.moveTo(InReview)
}

func (t *DevelopmentTicket) Merged() error {
	return t.moveTo(Merged)
}

func (t *DevelopmentTicket) Excluded() error {
	return t.moveTo(Excluded)
}

func (t DevelopmentTicket) IsOpen() bool {
	return !t.Status.IsTerminal()
}

func (t *DevelopmentTicket) moveTo(next TicketStatus) error {
	status, err := t.Status.transitionTo(next)
	if err != nil {
		return fmt.Errorf("issue %s: %w", t.Issue, err)
	}
	t.Status = status
	return nil
}

func isUnprintable(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}

func FindTicket(tickets []DevelopmentTicket, id string) (DevelopmentTicket, bool) {
	if id == "" {
		return DevelopmentTicket{}, false
	}
	for _, t := range tickets {
		if t.ID == id {
			return t, true
		}
	}
	return DevelopmentTicket{}, false
}
