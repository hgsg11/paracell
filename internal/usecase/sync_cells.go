package usecase

import (
	"context"

	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type SyncCellsOutput struct {
	Started []ticket.DevelopmentTicket
	Failed  []QueueStartFailure
}

type SyncCellsUseCase struct {
	Cells CellPort
	Fork  ForkCellUseCase
}

func (u SyncCellsUseCase) Execute(ctx context.Context) (SyncCellsOutput, error) {
	started, failures, err := (queueStarter{Cells: u.Cells, Fork: u.Fork}).StartReleased(ctx)
	if err != nil {
		return SyncCellsOutput{}, err
	}
	return SyncCellsOutput{Started: started, Failed: failures}, joinStartFailures(failures)
}
