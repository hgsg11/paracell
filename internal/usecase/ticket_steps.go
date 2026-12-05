package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type ticketStep func(set *CellSet, t ticket.DevelopmentTicket) (ticket.DevelopmentTicket, error)

func changeCellTicket(ctx context.Context, cells CellPort, identifier string, step ticketStep) (ticket.DevelopmentTicket, error) {
	var changed ticket.DevelopmentTicket
	if err := cells.UpdateCells(ctx, func(set CellSet) (CellSet, error) {
		_, group, err := set.resolve(identifier)
		if err != nil {
			return CellSet{}, err
		}
		current, err := set.groupTicket(group)
		if err != nil {
			return CellSet{}, err
		}
		if changed, err = step(&set, current); err != nil {
			return CellSet{}, err
		}
		return set, nil
	}); err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	return changed, nil
}

func implementTicket(set *CellSet, t ticket.DevelopmentTicket) (ticket.DevelopmentTicket, error) {
	if err := t.Implementing(); err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	return t, set.replaceTicket(t)
}

func reviewTicket(set *CellSet, t ticket.DevelopmentTicket) (ticket.DevelopmentTicket, error) {
	if err := t.InReview(); err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	return t, set.replaceTicket(t)
}

func startTicket(set *CellSet, ticketID string) error {
	t, ok := ticket.FindTicket(set.Tickets, ticketID)
	if !ok {
		return fmt.Errorf("ticket %q: %w", ticketID, domain.ErrNotFound)
	}
	if _, err := queue.FindTicketEntry(set.QueueEntries, ticketID); err != nil {
		return err
	}
	if _, err := implementTicket(set, t); err != nil {
		return err
	}
	set.QueueEntries = queue.WithoutTicketEntry(set.QueueEntries, ticketID)
	return nil
}

func mergeTicket(set *CellSet, t ticket.DevelopmentTicket) (ticket.DevelopmentTicket, error) {
	if err := t.Merged(); err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	if err := set.replaceTicket(t); err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	set.Plans.Release(t.ID)
	set.removeReview(t.ID)
	return t, nil
}

func excludeTicket(set *CellSet, t ticket.DevelopmentTicket) (ticket.DevelopmentTicket, error) {
	if err := set.Plans.Withdraw(t.ID); err != nil {
		if !errors.Is(err, plan.ErrHasDependents) {
			return ticket.DevelopmentTicket{}, err
		}
		issues, issuesErr := set.ticketIssues(set.Plans.Dependents(t.ID))
		if issuesErr != nil {
			return ticket.DevelopmentTicket{}, errors.Join(err, issuesErr)
		}
		return ticket.DevelopmentTicket{}, fmt.Errorf("issue %s cannot be excluded: issues %s modify the files it creates: %w", t.Issue, strings.Join(issues, ", "), err)
	}
	if err := t.Excluded(); err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	if err := set.replaceTicket(t); err != nil {
		return ticket.DevelopmentTicket{}, err
	}
	set.QueueEntries = queue.WithoutTicketEntry(set.QueueEntries, t.ID)
	set.removeReview(t.ID)
	return t, nil
}
