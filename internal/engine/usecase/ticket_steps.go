package usecase

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/plan"
	"github.com/hgsg11/paracell/internal/engine/domain/queue"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

func startTicket(set *CellSet, ticketID string) error {
	if _, ok := ticket.FindTicket(set.Tickets, ticketID); !ok {
		return fmt.Errorf("ticket %q: %w", ticketID, domain.ErrNotFound)
	}
	_, err := queue.FindTicketEntry(set.QueueEntries, ticketID)
	return err
}

func finishTicket(set *CellSet, t ticket.DevelopmentTicket) {
	set.Plans.Release(t.ID)
	set.removeTicket(t.ID)
}

func withdrawTicket(set *CellSet, t ticket.DevelopmentTicket) error {
	if err := set.Plans.Withdraw(t.ID); err != nil {
		if !errors.Is(err, plan.ErrHasDependents) {
			return err
		}
		issues, issuesErr := set.ticketIssues(set.Plans.Dependents(t.ID))
		if issuesErr != nil {
			return errors.Join(err, issuesErr)
		}
		return fmt.Errorf("issue %s cannot be withdrawn: issues %s modify the files it creates: %w", t.Issue, strings.Join(issues, ", "), err)
	}
	set.removeTicket(t.ID)
	return nil
}
