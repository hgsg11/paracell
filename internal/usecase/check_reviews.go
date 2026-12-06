package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/review"
)

type CheckReviewsUseCase struct {
	Config        ConfigPort
	Cells         CellPort
	ReviewFactory ReviewProviderFactory
}

func (u CheckReviewsUseCase) Execute(ctx context.Context) (map[string]review.ReviewOutcome, error) {
	set, err := u.Cells.LoadCells(ctx)
	if err != nil || len(set.Reviews) == 0 {
		return nil, err
	}
	port, err := reviewPort(ctx, u.Config, u.ReviewFactory)
	if errors.Is(err, ErrNoReview) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	checked, err := checkReviews(ctx, port, set)
	outcomes := make(map[string]review.ReviewOutcome, len(checked))
	for _, check := range checked {
		outcomes[check.Group.Name()] = check.Outcome
	}
	return outcomes, err
}

type reviewCheck struct {
	Group    cell.CellGroup
	TicketID string
	Outcome  review.ReviewOutcome
}

func checkReviews(ctx context.Context, port ReviewPort, set CellSet) ([]reviewCheck, error) {
	var checked []reviewCheck
	var checkErr error
	for _, rev := range set.Reviews {
		group, ok := set.ticketGroup(rev.TicketID)
		if !ok {
			continue
		}
		name := group.Name()
		pullRequests, err := pullRequestSources(rev, reviewSources(group, set.Targets))
		if err != nil {
			checkErr = errors.Join(checkErr, fmt.Errorf("cell %s: %w", name, err))
			continue
		}
		reports, err := fetchPullRequests(ctx, port, pullRequests)
		if err != nil {
			checkErr = errors.Join(checkErr, fmt.Errorf("cell %s: %w", name, err))
			continue
		}
		checked = append(checked, reviewCheck{Group: group, TicketID: rev.TicketID, Outcome: review.DecideReviewOutcome(pullRequestStatuses(reports))})
	}
	return checked, checkErr
}
