package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/review"
)

// SyncCellsOutput is what one paracell sync changed and what it left to a person.
type SyncCellsOutput struct {
	// Merged and Abandoned are the Cells sync finished, by name.
	Merged    []string
	Abandoned []string
	// Undecided are the Cells whose pull requests are partly merged and partly
	// closed; a person chooses paracell merged or paracell abandon.
	Undecided []string
	// Cleaned are the merged Cells sync cleaned; CleanFailed those whose clean
	// failed and stay in the state for the next sync.
	Cleaned     []string
	CleanFailed []CellCleanFailure
	// Started are the queued entries forked; Failed those whose fork failed.
	Started []queue.QueueEntry
	Failed  []QueueStartFailure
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

// errAlreadyFinished stops a state update whose Cell was finished meanwhile.
var errAlreadyFinished = errors.New("cell is already finished")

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

// cleanMerged cleans every Cell that sync cleans, with paracell clean. A Cell
// whose clean fails stays in the state, so the next sync tries it again.
func (u SyncCellsUseCase) cleanMerged(ctx context.Context, output *SyncCellsOutput) error {
	set, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return err
	}
	for _, commander := range set.Commanders {
		if !commander.IsCleanedBySync() {
			continue
		}
		// A Cell without its CellGroup is reported by the failing clean.
		name := commander.CellGroupID
		if group, ok := set.group(commander.CellGroupID); ok {
			name = group.Name().Value
		}
		if err := u.Clean.Execute(ctx, CleanCellInput{Cell: commander.CellGroupID, BySync: true}); err != nil {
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
		var change func(*cell.CommanderCell) error
		switch check.Outcome {
		case review.ReviewMerged:
			change = (*cell.CommanderCell).MarkMerged
		case review.ReviewClosed:
			change = (*cell.CommanderCell).MarkAbandoned
		case review.ReviewMixed:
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
		if check.Outcome == review.ReviewMerged {
			output.Merged = append(output.Merged, name)
		} else {
			output.Abandoned = append(output.Abandoned, name)
		}
	}
	return checkErr
}

// finishReviewed finishes the Cell like finishCommander, unless its Review is
// already gone: paracell review, merged, or abandon finished it first.
func finishReviewed(ctx context.Context, cells CellPort, groupID string, change func(*cell.CommanderCell) error) (bool, error) {
	err := cells.UpdateCells(ctx, func(set CellSet) (CellSet, error) {
		if _, ok := set.review(groupID); !ok {
			return CellSet{}, errAlreadyFinished
		}
		commander, group, err := set.cellByGroupID(groupID)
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
