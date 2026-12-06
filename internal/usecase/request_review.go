package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type RequestReviewInput struct {
	Cell  string
	Title *string
	Body  *string
}

type RequestReviewOutput struct {
	Cell             string
	Ended            bool
	Outcome          review.ReviewOutcome
	Approved         bool
	ExclusionBlocked error
	HandledSince     time.Time
	PullRequests     []ReviewedPullRequest
}

type ReviewedPullRequest struct {
	TargetName   string
	Number       string
	URL          string
	WorktreePath string
	NewEvents    []review.Event
}

type RequestReviewUseCase struct {
	Config        ConfigPort
	Cells         CellPort
	ReviewFactory ReviewProviderFactory
	IDs           IDGenerator
	Progress      ReviewProgressPort
	Sleep         func(ctx context.Context) error
}

func (u RequestReviewUseCase) Execute(ctx context.Context, input RequestReviewInput) (RequestReviewOutput, error) {
	templates, err := u.Config.Load(ctx)
	if err != nil {
		return RequestReviewOutput{}, err
	}
	if !templates.ReviewDriverType.Enabled() {
		_, err := (MarkCellInReviewUseCase{Cells: u.Cells}).Execute(ctx, MarkCellInReviewInput{Cell: input.Cell})
		return RequestReviewOutput{}, err
	}
	port, err := u.ReviewFactory.Review(templates.ReviewDriverType)
	if err != nil {
		return RequestReviewOutput{}, err
	}
	set, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return RequestReviewOutput{}, err
	}
	_, group, err := set.resolve(input.Cell)
	if err != nil {
		return RequestReviewOutput{}, err
	}
	current, err := set.groupTicket(group)
	if err != nil {
		return RequestReviewOutput{}, err
	}
	if current.Status.IsTerminal() {
		return RequestReviewOutput{}, fmt.Errorf("cell %s is already %s", group.Name().Value, current.Status)
	}
	sources := reviewSources(group, set.Targets)
	changes, err := inspectSources(ctx, port, sources)
	if err != nil {
		return RequestReviewOutput{}, err
	}
	if err := review.RequireCommitted(changes); err != nil {
		return RequestReviewOutput{}, err
	}
	if existing, ok := set.review(current.ID); ok {
		if input.Title != nil || input.Body != nil {
			return RequestReviewOutput{}, errors.New("the pull requests are already open: run paracell review without --title and --body-file")
		}
		if err := u.pushReview(ctx, port, existing, sources); err != nil {
			return RequestReviewOutput{}, err
		}
	} else {
		if input.Title == nil || input.Body == nil {
			return RequestReviewOutput{}, errors.New("the first paracell review requires --title and --body-file")
		}
		if err := review.RequireAnyCommits(changes); err != nil {
			return RequestReviewOutput{}, err
		}
		if err := u.openReview(ctx, port, group, current.ID, sources, changes, *input.Title, *input.Body); err != nil {
			return RequestReviewOutput{}, err
		}
	}
	if current.Status == ticket.Implementing {
		if _, err := changeCellTicket(ctx, u.Cells, group.ID, reviewTicket); err != nil {
			return RequestReviewOutput{}, err
		}
	}
	return u.wait(ctx, port, current.ID)
}

func inspectSources(ctx context.Context, port ReviewPort, sources []reviewSource) ([]review.WorktreeChanges, error) {
	changes := make([]review.WorktreeChanges, 0, len(sources))
	for _, source := range sources {
		change, err := port.InspectSource(ctx, source.Resource)
		if err != nil {
			return nil, fmt.Errorf("inspect %s: %w", source.Resource.WorktreePath, err)
		}
		changes = append(changes, change)
	}
	return changes, nil
}

func (u RequestReviewUseCase) openReview(ctx context.Context, port ReviewPort, group cell.CellGroup, ticketID string, sources []reviewSource, changes []review.WorktreeChanges, title string, body string) error {
	var refs []review.PullRequestRef
	for i, source := range sources {
		if !changes[i].Committed {
			continue
		}
		if err := port.Push(ctx, source.Resource); err != nil {
			return fmt.Errorf("push %s: %w", source.Resource.WorktreePath, err)
		}
		number, err := port.OpenPullRequest(ctx, source.Resource, group.Issue, title, body)
		if err != nil {
			return fmt.Errorf("open pull request for %s: %w", source.Resource.WorktreePath, err)
		}
		u.Progress.PullRequestOpened(source.TargetName, number)
		ref, err := review.NewPullRequestRef(source.TargetCellID, number)
		if err != nil {
			return err
		}
		refs = append(refs, ref)
	}
	created, err := review.NewReview(u.IDs.NewID(), ticketID, refs)
	if err != nil {
		return err
	}
	return u.Cells.UpdateCells(ctx, func(set CellSet) (CellSet, error) {
		if _, exists := set.review(ticketID); exists {
			return CellSet{}, fmt.Errorf("cell %s already has a review", group.Name().Value)
		}
		set.Reviews = append(set.Reviews, created)
		return set, nil
	})
}

func (u RequestReviewUseCase) pushReview(ctx context.Context, port ReviewPort, r review.Review, sources []reviewSource) error {
	pullRequests, err := pullRequestSources(r, sources)
	if err != nil {
		return err
	}
	for _, pullRequest := range pullRequests {
		if err := port.Push(ctx, pullRequest.Resource); err != nil {
			return fmt.Errorf("push %s: %w", pullRequest.Resource.WorktreePath, err)
		}
	}
	u.Progress.PullRequestsPushed(r.PullRequests)
	return nil
}

func (u RequestReviewUseCase) wait(ctx context.Context, port ReviewPort, ticketID string) (RequestReviewOutput, error) {
	u.Progress.ReviewWaiting()
	for {
		output, done, err := u.poll(ctx, port, ticketID)
		if err != nil || done {
			return output, err
		}
		if err := u.Sleep(ctx); err != nil {
			return RequestReviewOutput{}, err
		}
	}
}

func (u RequestReviewUseCase) poll(ctx context.Context, port ReviewPort, ticketID string) (RequestReviewOutput, bool, error) {
	set, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return RequestReviewOutput{}, true, err
	}
	group, ok := set.ticketGroup(ticketID)
	if !ok {
		return RequestReviewOutput{}, true, fmt.Errorf("cell of ticket %q: %w", ticketID, domain.ErrNotFound)
	}
	rev, ok := set.review(ticketID)
	if !ok {
		return RequestReviewOutput{Cell: group.Name().Value, Ended: true}, true, nil
	}
	pullRequests, err := pullRequestSources(rev, reviewSources(group, set.Targets))
	if err != nil {
		return RequestReviewOutput{}, true, err
	}
	reports, err := fetchPullRequests(ctx, port, pullRequests)
	if err != nil {
		return RequestReviewOutput{}, true, err
	}
	statuses := pullRequestStatuses(reports)
	output := RequestReviewOutput{
		Cell:         group.Name().Value,
		Outcome:      review.DecideReviewOutcome(statuses),
		Approved:     review.IsReviewApproved(statuses),
		HandledSince: rev.HandledUntil,
	}
	var unhandled []review.Event
	for i, pullRequest := range pullRequests {
		events := rev.UnhandledEvents(reports[i].Events)
		unhandled = append(unhandled, events...)
		output.PullRequests = append(output.PullRequests, ReviewedPullRequest{
			TargetName:   pullRequest.TargetName,
			Number:       pullRequest.Number,
			URL:          reports[i].URL,
			WorktreePath: pullRequest.Resource.WorktreePath,
			NewEvents:    events,
		})
	}
	switch output.Outcome {
	case review.ReviewMerged:
		if _, err := changeCellTicket(ctx, u.Cells, group.ID, mergeTicket); err != nil {
			return RequestReviewOutput{}, true, err
		}
		return output, true, nil
	case review.ReviewClosed:
		_, err := changeCellTicket(ctx, u.Cells, group.ID, excludeTicket)
		if errors.Is(err, plan.ErrHasDependents) {
			output.ExclusionBlocked = err
			return output, true, nil
		}
		if err != nil {
			return RequestReviewOutput{}, true, err
		}
		return output, true, nil
	case review.ReviewMixed:
		return output, true, nil
	}
	if len(unhandled) == 0 && !output.Approved {
		return output, false, nil
	}
	if len(unhandled) > 0 {
		if err := u.acknowledge(ctx, ticketID, unhandled); err != nil {
			return RequestReviewOutput{}, true, err
		}
	}
	return output, true, nil
}

func (u RequestReviewUseCase) acknowledge(ctx context.Context, ticketID string, events []review.Event) error {
	return u.Cells.UpdateCells(ctx, func(set CellSet) (CellSet, error) {
		r, ok := set.review(ticketID)
		if !ok {
			return CellSet{}, fmt.Errorf("review of ticket %q: %w", ticketID, domain.ErrNotFound)
		}
		if err := r.AcknowledgeEvents(events); err != nil {
			return CellSet{}, err
		}
		if err := set.replaceReview(r); err != nil {
			return CellSet{}, err
		}
		return set, nil
	})
}
