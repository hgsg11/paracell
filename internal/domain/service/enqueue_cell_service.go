package service

import (
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
)

// EnqueueCellService adds the entry of issue to the Queue after the rules that
// span the Queue and the Cells: the issue and the Cell name it forks into are
// not used by a CellGroup, and the Cell name is not used by another queued
// entry. It does not change its arguments; it returns the Queue with the new
// entry.
func EnqueueCellService(q queue.Queue, groups []cell.CellGroup, id, issue string, plan queue.ChangePlan, request queue.ForkRequest, existing queue.ExistingPaths) (queue.Queue, queue.QueueEntry, error) {
	name := cell.NewCellName(issue)
	if err := cell.EnsureCommanderCellUniqueService(groups, issue, name); err != nil {
		return queue.Queue{}, queue.QueueEntry{}, err
	}
	// The same issue is left to Queue.Enqueue, which reports it as a duplicate issue.
	for _, entry := range q.Entries {
		if entry.Issue != issue && cell.NewCellName(entry.Issue) == name {
			return queue.Queue{}, queue.QueueEntry{}, fmt.Errorf("queue entry with cell name %q already exists", name.Value)
		}
	}
	entry, err := q.Enqueue(id, issue, plan, request, existing)
	if err != nil {
		return queue.Queue{}, queue.QueueEntry{}, err
	}
	return q, entry, nil
}
