package service

import (
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/review"
)

// FinishedCommanderCell is the state that finishing a CommanderCell leaves: the
// Cell in its terminal progress, the Reviews without its CellGroup's Review,
// and the Queue without the entry it started from.
type FinishedCommanderCell struct {
	Commander cell.CommanderCell
	Reviews   []review.Review
	Queue     queue.Queue
}

// FinishCommanderCellService moves the CommanderCell to merged or abandoned with
// change, then removes the Review of its CellGroup and the QueueEntry the group
// started from, so the entries that waited for it can start. It does not change
// its arguments. It returns an error without a result when the CommanderCell is
// not in the CellGroup, when change fails, or when change leaves the Cell
// unfinished.
func FinishCommanderCellService(commander cell.CommanderCell, group cell.CellGroup, reviews []review.Review, q queue.Queue, change func(*cell.CommanderCell) error) (FinishedCommanderCell, error) {
	if commander.CellGroupID != group.ID {
		return FinishedCommanderCell{}, fmt.Errorf("commander cell %q is not in CellGroup %q", commander.ID, group.ID)
	}
	if err := change(&commander); err != nil {
		return FinishedCommanderCell{}, err
	}
	if !commander.Progress.IsTerminal() {
		return FinishedCommanderCell{}, fmt.Errorf("commander cell %q did not finish: progress is %s", commander.ID, commander.Progress)
	}
	// An entry that is already gone has nothing left to release.
	if group.QueueEntryID != "" {
		if err := q.Remove(group.QueueEntryID); err != nil && !errors.Is(err, domain.ErrNotFound) {
			return FinishedCommanderCell{}, err
		}
	}
	return FinishedCommanderCell{
		Commander: commander,
		Reviews:   review.WithoutCellGroupReview(reviews, group.ID),
		Queue:     q,
	}, nil
}
