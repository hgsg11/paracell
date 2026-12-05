package ticket

import (
	"fmt"
	"strings"
	"unicode"
)

type DevelopmentTicketFactory struct{}

func (DevelopmentTicketFactory) Restore(id, issue, title, status string, version uint64) (DevelopmentTicket, error) {
	t, err := NewDevelopmentTicket(id, issue, strings.Map(replaceUnprintable, title))
	if err != nil {
		return DevelopmentTicket{}, fmt.Errorf("restore ticket %q: %w", id, err)
	}
	validated, err := NewTicketStatus(status)
	if err != nil {
		return DevelopmentTicket{}, fmt.Errorf("restore ticket %q: %w", id, err)
	}
	if version == 0 {
		return DevelopmentTicket{}, fmt.Errorf("restore ticket %q: version must be greater than zero", id)
	}
	t.Status, t.Version = validated, version
	return t, nil
}

func replaceUnprintable(r rune) rune {
	if isUnprintable(r) && !unicode.IsSpace(r) {
		return unicode.ReplacementChar
	}
	return r
}
