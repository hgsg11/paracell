package service

import (
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
)

// RestoreQueueService rebuilds the persisted Queue with queue.QueueFactory
// after applying the CellGroup note rule to each stored note, the rule
// EnqueueCellService applied when the entry was enqueued. It does not change
// raw.
func RestoreQueueService(raw []queue.RestoredQueueEntry) (queue.Queue, error) {
	normalized := append([]queue.RestoredQueueEntry(nil), raw...)
	for i, stored := range normalized {
		if stored.Note == "" {
			continue
		}
		note, err := cell.NormalizeCellNote(stored.Note)
		if err != nil {
			return queue.Queue{}, fmt.Errorf("restore queue entry %q: %w", stored.ID, err)
		}
		normalized[i].Note = note
	}
	return queue.QueueFactory{}.Restore(normalized)
}
