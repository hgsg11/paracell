package usecase

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/service"
)

type DequeueCellInput struct {
	Issue string
}

type DequeueCellUseCase struct {
	Cells CellPort
}

// Execute removes a waiting entry. The entries that waited only for it are
// started by paracell sync. A running entry, one a CellGroup refers to, is
// released only by merged or abandon.
func (u DequeueCellUseCase) Execute(ctx context.Context, input DequeueCellInput) (queue.QueueEntry, error) {
	var removed queue.QueueEntry
	if err := u.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		entry, ok := latest.Queue.EntryForIssue(input.Issue)
		if !ok {
			return CellSet{}, fmt.Errorf("queue entry for issue %q not found", input.Issue)
		}
		if group, running := service.FindQueueEntryCellGroupService(latest.Groups, entry.ID); running {
			return CellSet{}, fmt.Errorf("queue entry %q is already running as cell %s; use paracell merged or paracell abandon", input.Issue, group.Name().Value)
		}
		if err := latest.Queue.Remove(entry.ID); err != nil {
			return CellSet{}, err
		}
		removed = entry
		return latest, nil
	}); err != nil {
		return queue.QueueEntry{}, err
	}
	return removed, nil
}
