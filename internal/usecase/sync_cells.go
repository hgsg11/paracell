package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/service"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type SyncCellsOutput struct {
	Merged      []string
	Excluded    []string
	Undecided   []string
	Held        []CellHold
	Cleaned     []string
	CleanFailed []CellCleanFailure
	Started     []ticket.DevelopmentTicket
	Failed      []QueueStartFailure
}

type CellHold struct {
	Cell string
	Err  error
}

// CellCleanFailure is a merged Cell whose clean failed, with the reason.
type CellCleanFailure struct {
	Cell string
	Err  error
}

// SyncCellsUseCase reflects the provider's pull request states on the Cells in
// review, cleans the merged Cells, and then starts the queued entries that no
// longer wait. It is the only place that forks queued entries and the only one
// that cleans Cells automatically. It never merges.
type SyncCellsUseCase struct {
	Config        ConfigPort
	Cells         CellPort
	ReviewFactory ReviewProviderFactory
	Clean         CleanCellUseCase
	Fork          ForkCellUseCase
}

var errAlreadyFinished = errors.New("ticket is already finished")

// Execute finishes every Cell whose pull requests are all merged or all closed,
// cleans every merged Cell however it was merged, then forks the startable
// entries in Sequence order. Running it again changes nothing more. Without a
// review provider it only cleans and starts. A Cell whose pull requests cannot
// be read or whose clean fails is skipped; the error joins those failures and
// the failed starts, while the output still holds everything sync did.
func (u SyncCellsUseCase) Execute(ctx context.Context) (SyncCellsOutput, error) {
	var output SyncCellsOutput
	reviewErr := u.reflectReviews(ctx, &output)
	cleanErr := u.cleanMerged(ctx, &output)
	started, failures, err := (queueStarter{Cells: u.Cells, Fork: u.Fork}).StartReleased(ctx)
	output.Started, output.Failed = started, failures
	return output, errors.Join(reviewErr, cleanErr, joinCleanFailures(output.CleanFailed), err, joinStartFailures(failures))
}

func (u SyncCellsUseCase) cleanMerged(ctx context.Context, output *SyncCellsOutput) error {
	set, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return err
	}
	for _, group := range set.Groups {
		if !service.IsCleanedBySyncService(group, set.Tickets) {
			continue
		}
		name := group.Name().Value
		if err := u.Clean.Execute(ctx, CleanCellInput{Cell: group.ID, BySync: true}); err != nil {
			output.CleanFailed = append(output.CleanFailed, CellCleanFailure{Cell: name, Err: err})
			continue
		}
		output.Cleaned = append(output.Cleaned, name)
	}
	return nil
}

func joinCleanFailures(failures []CellCleanFailure) error {
	var err error
	for _, failure := range failures {
		err = errors.Join(err, fmt.Errorf("clean cell %q: %w", failure.Cell, failure.Err))
	}
	return err
}

func (u SyncCellsUseCase) reflectReviews(ctx context.Context, output *SyncCellsOutput) error {
	set, err := u.Cells.LoadCells(ctx)
	if err != nil || len(set.Reviews) == 0 {
		return err
	}
	port, err := reviewPort(ctx, u.Config, u.ReviewFactory)
	if errors.Is(err, ErrNoReview) {
		return nil
	}
	if err != nil {
		return err
	}
	checked, checkErr := checkReviews(ctx, port, set)
	for _, check := range checked {
		name := check.Group.Name().Value
		var step ticketStep
		switch check.Outcome {
		case review.ReviewMerged:
			step = mergeTicket
		case review.ReviewClosed:
			step = excludeTicket
		case review.ReviewMixed:
			output.Undecided = append(output.Undecided, name)
			continue
		default:
			continue
		}
		finished, err := finishReviewed(ctx, u.Cells, check.TicketID, step)
		if errors.Is(err, plan.ErrHasDependents) {
			output.Held = append(output.Held, CellHold{Cell: name, Err: err})
			continue
		}
		if err != nil {
			checkErr = errors.Join(checkErr, err)
			continue
		}
		if !finished {
			continue
		}
		if check.Outcome == review.ReviewMerged {
			output.Merged = append(output.Merged, name)
		} else {
			output.Excluded = append(output.Excluded, name)
		}
	}
	return checkErr
}

func finishReviewed(ctx context.Context, cells CellPort, ticketID string, step ticketStep) (bool, error) {
	err := cells.UpdateCells(ctx, func(set CellSet) (CellSet, error) {
		if _, ok := set.review(ticketID); !ok {
			return CellSet{}, errAlreadyFinished
		}
		current, ok := ticket.FindTicket(set.Tickets, ticketID)
		if !ok {
			return CellSet{}, fmt.Errorf("ticket %q: %w", ticketID, domain.ErrNotFound)
		}
		if current.Status.IsTerminal() {
			return CellSet{}, errAlreadyFinished
		}
		if _, err := step(&set, current); err != nil {
			return CellSet{}, err
		}
		return set, nil
	})
	if errors.Is(err, errAlreadyFinished) {
		return false, nil
	}
	return err == nil, err
}
