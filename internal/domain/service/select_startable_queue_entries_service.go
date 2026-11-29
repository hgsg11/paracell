package service

import (
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
)

// SelectStartableQueueEntriesService returns the waiting entries, those no
// CellGroup refers to, that have no blocker, in Sequence order.
func SelectStartableQueueEntriesService(q queue.Queue, groups []cell.CellGroup) []queue.QueueEntry {
	var startable []queue.QueueEntry
	for _, entry := range q.Entries {
		if _, running := FindQueueEntryCellGroupService(groups, entry.ID); running {
			continue
		}
		if len(q.Blockers(entry.ID)) == 0 {
			startable = append(startable, entry)
		}
	}
	queue.SortQueueEntries(startable)
	return startable
}

// FindQueueEntryCellGroupService returns the CellGroup started from the entry.
// An entry without one is waiting.
func FindQueueEntryCellGroupService(groups []cell.CellGroup, entryID string) (cell.CellGroup, bool) {
	if entryID == "" {
		return cell.CellGroup{}, false
	}
	for _, group := range groups {
		if group.QueueEntryID == entryID {
			return group, true
		}
	}
	return cell.CellGroup{}, false
}
