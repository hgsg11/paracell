package review

import (
	"fmt"
	"time"
)

// PullRequestRef is one pull request opened for a TargetCell. Number is the
// provider's number as a string, so that it also fits merge requests and other
// providers. The pull request state is not part of it: the provider holds it.
type PullRequestRef struct {
	TargetCellID string
	Number       string
}

func NewPullRequestRef(targetCellID string, number string) (PullRequestRef, error) {
	if targetCellID == "" || number == "" {
		return PullRequestRef{}, fmt.Errorf("pull request target cell and number are required")
	}
	return PullRequestRef{TargetCellID: targetCellID, Number: number}, nil
}

type Review struct {
	ID           string
	TicketID     string
	PullRequests []PullRequestRef
	HandledUntil time.Time
	Version      uint64
}

func NewReview(id string, ticketID string, pullRequests []PullRequestRef) (Review, error) {
	if id == "" || ticketID == "" {
		return Review{}, fmt.Errorf("review id and ticket reference are required")
	}
	if len(pullRequests) == 0 {
		return Review{}, fmt.Errorf("review requires at least one pull request")
	}
	targets := make(map[string]struct{}, len(pullRequests))
	for _, pullRequest := range pullRequests {
		validated, err := NewPullRequestRef(pullRequest.TargetCellID, pullRequest.Number)
		if err != nil {
			return Review{}, err
		}
		if _, exists := targets[validated.TargetCellID]; exists {
			return Review{}, fmt.Errorf("target cell %q has more than one pull request", validated.TargetCellID)
		}
		targets[validated.TargetCellID] = struct{}{}
	}
	return Review{ID: id, TicketID: ticketID, PullRequests: append([]PullRequestRef(nil), pullRequests...)}, nil
}

// Acknowledge records that the events up to until were delivered. It only
// moves HandledUntil forward.
func (r *Review) Acknowledge(until time.Time) error {
	if until.Before(r.HandledUntil) {
		return fmt.Errorf("review handled time cannot move back from %s to %s", r.HandledUntil.Format(time.RFC3339), until.Format(time.RFC3339))
	}
	r.HandledUntil = until
	return nil
}

func WithoutTicketReview(reviews []Review, ticketID string) []Review {
	kept := make([]Review, 0, len(reviews))
	for _, r := range reviews {
		if r.TicketID != ticketID {
			kept = append(kept, r)
		}
	}
	return kept
}
