package usecase

import (
	"context"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

type DoneTicketInput struct {
	Issue string
}

type DoneTicketUseCase struct {
	Cells CellPort
	Clean CleanCellUseCase
}

func (u DoneTicketUseCase) Execute(ctx context.Context, input DoneTicketInput) error {
	if input.Issue == "" {
		return fmt.Errorf("issue is required")
	}
	set, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return err
	}
	done, ok := ticket.FindIssueTicket(set.Tickets, input.Issue)
	if !ok {
		return nil
	}
	if group, started := cell.FindTicketGroup(set.Groups, done.ID); started {
		if err := u.Clean.Execute(ctx, CleanCellInput{Cell: group.ID()}); err != nil {
			return err
		}
	}
	return u.Cells.UpdateCells(ctx, func(latest CellSet) (CellSet, error) {
		current, ok := ticket.FindTicket(latest.Tickets, done.ID)
		if !ok {
			return latest, nil
		}
		finishTicket(&latest, current)
		return latest, nil
	})
}
