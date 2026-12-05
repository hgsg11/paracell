package usecase

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type MergeCellInput struct {
	Cell string
	// Method is how the open pull requests are merged; empty means MergeCommit.
	Method MergeMethod
}

// MergeCellUseCase merges the pull requests of a Cell in review on the
// provider. A person decides to merge; Paracell carries it out.
type MergeCellUseCase struct {
	Config        ConfigPort
	Cells         CellPort
	ReviewFactory ReviewProviderFactory
}

func (u MergeCellUseCase) Execute(ctx context.Context, input MergeCellInput) (ticket.DevelopmentTicket, error) {
	set, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	_, group, err := set.resolve(input.Cell)
	if err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	current, err := set.groupTicket(group)
	if err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	review, ok := set.review(current.ID)
	if !ok {
		return ticket.DevelopmentTicket{}, fmt.Errorf("cell %s: %w", group.Name().Value, ErrNoReview)
	}
	port, err := reviewPort(ctx, u.Config, u.ReviewFactory)
	if err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	pullRequests, err := pullRequestSources(review, reviewSources(group, set.Targets))
	if err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	reports, err := fetchPullRequests(ctx, port, pullRequests)
	if err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	method := input.Method
	if method == "" {
		method = MergeCommit
	}
	if err := mergeOpenPullRequests(ctx, port, pullRequests, reports, method); err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	return changeCellTicket(ctx, u.Cells, group.ID, mergeTicket)
}
