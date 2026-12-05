package queue

import "fmt"

type QueueEntryFactory struct{}

func (QueueEntryFactory) Restore(id, ticketID, template, prefix, command string, version uint64) (QueueEntry, error) {
	request, err := NewForkRequest(template, prefix, command)
	if err != nil {
		return QueueEntry{}, fmt.Errorf("restore queue entry %q: %w", id, err)
	}
	entry, err := NewQueueEntry(id, ticketID, request)
	if err != nil {
		return QueueEntry{}, fmt.Errorf("restore queue entry %q: %w", id, err)
	}
	if version == 0 {
		return QueueEntry{}, fmt.Errorf("restore queue entry %q: version must be greater than zero", id)
	}
	entry.Version = version
	return entry, nil
}
