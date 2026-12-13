package ticket

import (
	"errors"
	"fmt"
	"strings"
)

type BoardColumns struct {
	planning     string
	ready        string
	queued       string
	implementing string
	inReview     string
	done         string
	notPlanned   string
}

func NewBoardColumns(planning, ready, queued, implementing, inReview, done, notPlanned string) (BoardColumns, error) {
	columns := BoardColumns{
		planning:     strings.TrimSpace(planning),
		ready:        strings.TrimSpace(ready),
		queued:       strings.TrimSpace(queued),
		implementing: strings.TrimSpace(implementing),
		inReview:     strings.TrimSpace(inReview),
		done:         strings.TrimSpace(done),
		notPlanned:   strings.TrimSpace(notPlanned),
	}
	seen := map[string]bool{}
	for _, name := range []string{columns.planning, columns.ready, columns.queued, columns.implementing, columns.inReview, columns.done, columns.notPlanned} {
		if name == "" {
			return BoardColumns{}, errors.New("board column names must not be empty")
		}
		if seen[name] {
			return BoardColumns{}, fmt.Errorf("board column %q is used for more than one stage", name)
		}
		seen[name] = true
	}
	return columns, nil
}

func (c BoardColumns) Ready() string { return c.ready }

func (c BoardColumns) NotPlanned() string { return c.notPlanned }

func (c BoardColumns) ColumnOf(status TicketStatus) (string, error) {
	switch status {
	case StatusQueued:
		return c.queued, nil
	case StatusImplementing:
		return c.implementing, nil
	case StatusInReview:
		return c.inReview, nil
	case StatusDone:
		return c.done, nil
	case StatusAbandoned, StatusDropped:
		return c.notPlanned, nil
	default:
		return "", fmt.Errorf("no board column for ticket status %q", status)
	}
}

func (c BoardColumns) IsWithdrawal(column string) bool {
	return column == c.planning || column == c.notPlanned
}

func (c BoardColumns) IsFinal(column string) bool {
	return column == c.done || column == c.notPlanned
}
