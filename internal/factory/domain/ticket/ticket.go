package ticket

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var ErrTransitionRejected = errors.New("ticket transition rejected")

var abandonableStatuses = []TicketStatus{StatusImplementing, StatusInReview}

type Ticket struct {
	issue            string
	status           TicketStatus
	pullRequest      int
	handledFeedback  []string
	abandonRequested bool
}

func NewTicket(issue string) (Ticket, error) {
	issue = strings.TrimSpace(issue)
	if issue == "" {
		return Ticket{}, errors.New("ticket issue is required")
	}
	return Ticket{issue: issue, status: StatusQueued}, nil
}

func (t Ticket) Issue() string { return t.issue }

func (t Ticket) Status() TicketStatus { return t.status }

func (t Ticket) PullRequest() int { return t.pullRequest }

func (t Ticket) IsAbandonRequested() bool { return t.abandonRequested }

func (t *Ticket) Start() error {
	return t.move(StatusImplementing, StatusQueued)
}

func (t *Ticket) Drop() error {
	return t.move(StatusDropped, StatusQueued)
}

func (t *Ticket) OpenReview(pullRequest int) error {
	if pullRequest <= 0 {
		return fmt.Errorf("ticket %s: pull request number must be positive, got %d", t.issue, pullRequest)
	}
	if err := t.move(StatusInReview, StatusImplementing); err != nil {
		return err
	}
	t.pullRequest = pullRequest
	return nil
}

func (t *Ticket) Complete() error {
	return t.move(StatusDone, StatusInReview)
}

func (t *Ticket) RequestAbandon() error {
	if !slices.Contains(abandonableStatuses, t.status) {
		return fmt.Errorf("ticket %s cannot be abandoned in %s: %w", t.issue, t.status, ErrTransitionRejected)
	}
	t.abandonRequested = true
	return nil
}

func (t *Ticket) Abandon() error {
	return t.move(StatusAbandoned, abandonableStatuses...)
}

func (t Ticket) UnhandledFeedback(items []Feedback) []Feedback {
	var unhandled []Feedback
	for _, item := range items {
		if item.IsFromAgent() || slices.Contains(t.handledFeedback, item.ID) {
			continue
		}
		unhandled = append(unhandled, item)
	}
	return unhandled
}

func (t *Ticket) HandleFeedback(items []Feedback) {
	handled := slices.Clone(t.handledFeedback)
	for _, item := range items {
		if !slices.Contains(handled, item.ID) {
			handled = append(handled, item.ID)
		}
	}
	t.handledFeedback = handled
}

func (t *Ticket) move(to TicketStatus, from ...TicketStatus) error {
	if !slices.Contains(from, t.status) {
		return fmt.Errorf("ticket %s cannot move from %s to %s: %w", t.issue, t.status, to, ErrTransitionRejected)
	}
	t.status = to
	return nil
}
