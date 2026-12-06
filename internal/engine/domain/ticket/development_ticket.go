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
	return DevelopmentTicket{ID: id, Issue: issue, Title: normalized}, nil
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

func FindIssueTicket(tickets []DevelopmentTicket, issue string) (DevelopmentTicket, bool) {
	for _, t := range tickets {
		if t.Issue == issue {
			return t, true
		}
	}
	return DevelopmentTicket{}, false
}

func WithoutTicket(tickets []DevelopmentTicket, id string) []DevelopmentTicket {
	kept := make([]DevelopmentTicket, 0, len(tickets))
	for _, t := range tickets {
		if t.ID != id {
			kept = append(kept, t)
		}
	}
	return kept
}
