package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain"
)

// QueueStartFailure is a waiting entry whose fork failed, with the reason.
type QueueStartFailure struct {
	Entry domain.QueueEntry
	Err   error
}

// queueStarter forks the queued entries that no longer wait for anyone. Only
// paracell sync uses it, so a Cell is never created from inside another Cell.
type queueStarter struct {
	Cells CellPort
	Fork  ForkCellUseCase
}

// StartReleased forks every waiting entry without blockers, in Sequence order,
// and returns the entries it started and the ones whose fork failed. When two
// processes start the same entry, the issue uniqueness check in fork fails the
// second. A fork that fails after creating the CellGroup leaves it failed, so
// the entry counts as running until it is abandoned; one that fails before
// stays waiting and is tried again by the next call.
func (s queueStarter) StartReleased(ctx context.Context) ([]domain.QueueEntry, []QueueStartFailure, error) {
	set, err := s.Cells.LoadCells(ctx)
	if err != nil {
		return nil, nil, err
	}
	var started []domain.QueueEntry
	var failures []QueueStartFailure
	for _, entry := range domain.SelectStartableQueueEntriesService(set.Queue, set.Groups) {
		var note *string
		if entry.Request.Note != "" {
			value := entry.Request.Note
			note = &value
		}
		if _, err := s.Fork.Execute(ctx, ForkCellInput{
			Issue: entry.Issue, Template: entry.Request.Template, Prefix: entry.Request.Prefix,
			Command: entry.Request.Command, Note: note, QueueEntryID: entry.ID,
		}); err != nil {
			failures = append(failures, QueueStartFailure{Entry: entry, Err: err})
			continue
		}
		started = append(started, entry)
	}
	return started, failures, nil
}

// finishCommander moves the resolved Cell to merged or abandoned and removes
// its Review and the QueueEntry it started from in the same state update. The
// entries that waited for it are started by the next paracell sync.
func finishCommander(ctx context.Context, cells CellPort, identifier string, change func(*domain.CommanderCell) error) (domain.CommanderCell, error) {
	var updated domain.CommanderCell
	if err := cells.UpdateCells(ctx, func(set CellSet) (CellSet, error) {
		commander, group, err := set.resolve(identifier)
		if err != nil {
			return CellSet{}, err
		}
		if updated, err = finishInSet(&set, commander, group, change); err != nil {
			return CellSet{}, err
		}
		return set, nil
	}); err != nil {
		return domain.CommanderCell{}, err
	}
	return updated, nil
}

// finishInSet applies change to the Cell and removes its Review and QueueEntry.
func finishInSet(set *CellSet, commander domain.CommanderCell, group domain.CellGroup, change func(*domain.CommanderCell) error) (domain.CommanderCell, error) {
	if err := change(&commander); err != nil {
		return domain.CommanderCell{}, err
	}
	if err := set.replaceCommander(commander); err != nil {
		return domain.CommanderCell{}, err
	}
	set.removeReview(group.ID)
	// An entry that is already gone has nothing left to release.
	if group.QueueEntryID != "" {
		if err := set.Queue.Remove(group.QueueEntryID); err != nil && !errors.Is(err, domain.ErrNotFound) {
			return domain.CommanderCell{}, err
		}
	}
	return commander, nil
}

func joinStartFailures(failures []QueueStartFailure) error {
	var err error
	for _, failure := range failures {
		err = errors.Join(err, fmt.Errorf("start queued cell %q: %w", failure.Entry.Issue, failure.Err))
	}
	return err
}
