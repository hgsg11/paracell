package usecase

import (
	"context"
	"errors"

	"github.com/hgsg11/paracell/internal/domain"
)

// SyncCellsOutput is what one paracell sync changed and what it left to a person.
type SyncCellsOutput struct {
	// Merged and Abandoned are the Cells sync finished, by name.
	Merged    []string
	Abandoned []string
	// Undecided are the Cells whose pull requests are partly merged and partly
	// closed; a person chooses paracell merged or paracell abandon.
	Undecided []string
	// Started are the queued entries forked; Failed those whose fork failed.
	Started []domain.QueueEntry
	Failed  []QueueStartFailure
}

// SyncCellsUseCase reflects the provider's pull request states on the Cells in
// review and then starts the queued entries that no longer wait. It is the only
// place that forks queued entries. It never merges.
type SyncCellsUseCase struct {
	Config        ConfigPort
	Cells         CellPort
	ReviewFactory ReviewProviderFactory
	Fork          ForkCellUseCase
}

// errAlreadyFinished stops a state update whose Cell was finished meanwhile.
var errAlreadyFinished = errors.New("cell is already finished")

// Execute finishes every Cell whose pull requests are all merged or all closed,
// then forks the startable entries in Sequence order. Running it again changes
// nothing more. Without a review provider it only starts entries. A Cell whose
// pull requests cannot be read is skipped; the error joins those failures and
// the failed starts, while the output still holds everything sync did.
func (u SyncCellsUseCase) Execute(ctx context.Context) (SyncCellsOutput, error) {
	var output SyncCellsOutput
	reviewErr := u.reflectReviews(ctx, &output)
	started, failures, err := (queueStarter{Cells: u.Cells, Fork: u.Fork}).StartReleased(ctx)
	output.Started, output.Failed = started, failures
	return output, errors.Join(reviewErr, err, joinStartFailures(failures))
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
		var change func(*domain.CommanderCell) error
		switch check.Outcome {
		case domain.ReviewMerged:
			change = (*domain.CommanderCell).MarkMerged
		case domain.ReviewClosed:
			change = (*domain.CommanderCell).MarkAbandoned
		case domain.ReviewMixed:
			output.Undecided = append(output.Undecided, name)
			continue
		default:
			continue
		}
		finished, err := finishReviewed(ctx, u.Cells, check.Group.ID, change)
		if err != nil {
			checkErr = errors.Join(checkErr, err)
			continue
		}
		if !finished {
			continue
		}
		if check.Outcome == domain.ReviewMerged {
			output.Merged = append(output.Merged, name)
		} else {
			output.Abandoned = append(output.Abandoned, name)
		}
	}
	return checkErr
}

// finishReviewed finishes the Cell like finishCommander, unless its Review is
// already gone: paracell review, merged, or abandon finished it first.
func finishReviewed(ctx context.Context, cells CellPort, groupID string, change func(*domain.CommanderCell) error) (bool, error) {
	err := cells.UpdateCells(ctx, func(set CellSet) (CellSet, error) {
		if _, ok := set.review(groupID); !ok {
			return CellSet{}, errAlreadyFinished
		}
		commander, group, err := set.resolve(groupID)
		if err != nil {
			return CellSet{}, err
		}
		if commander.Progress.IsTerminal() {
			return CellSet{}, errAlreadyFinished
		}
		if _, err := finishInSet(&set, commander, group, change); err != nil {
			return CellSet{}, err
		}
		return set, nil
	})
	if errors.Is(err, errAlreadyFinished) {
		return false, nil
	}
	return err == nil, err
}
