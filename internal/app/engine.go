package app

import (
	"os"
	"path/filepath"

	"github.com/hgsg11/paracell/internal/engine/adapter/agent"
	"github.com/hgsg11/paracell/internal/engine/adapter/celldir"
	"github.com/hgsg11/paracell/internal/engine/adapter/config"
	"github.com/hgsg11/paracell/internal/engine/adapter/id"
	"github.com/hgsg11/paracell/internal/engine/adapter/process"
	"github.com/hgsg11/paracell/internal/engine/adapter/provider"
	"github.com/hgsg11/paracell/internal/engine/adapter/state"
	"github.com/hgsg11/paracell/internal/engine/adapter/system"
	"github.com/hgsg11/paracell/internal/engine/adapter/workspacefile"
	"github.com/hgsg11/paracell/internal/engine/query"
	"github.com/hgsg11/paracell/internal/engine/usecase"
)

type Engine struct {
	Config           usecase.ConfigPort
	CellViews        query.CellViewQuery
	QueueViews       query.QueueViewQuery
	TicketViews      query.TicketViewQuery
	Init             usecase.InitProjectUseCase
	Enqueue          usecase.EnqueueCellUseCase
	Dequeue          usecase.DequeueCellUseCase
	Start            usecase.StartTicketUseCase
	Fork             usecase.ForkCellUseCase
	Clean            usecase.CleanCellUseCase
	Done             usecase.DoneTicketUseCase
	Abandon          usecase.AbandonTicketUseCase
	MarkPending      usecase.MarkCellPendingUseCase
	MarkReady        usecase.MarkCellReadyUseCase
	EnterCell        usecase.EnterCellUseCase
	EnterRoot        usecase.EnterRootWorkspaceUseCase
	Exit             usecase.ExitWorkspaceUseCase
	RunTicketCommand usecase.RunTicketCommandUseCase
}

func NewEngine(root string, runner system.Runner) Engine {
	configAdapter := config.NewYAMLConfigAdapter(filepath.Join(root, "paracell.yaml"))
	cells := state.NewSQLiteCellAdapter(filepath.Join(root, ".paracell", "state.db"))
	providers := provider.NewFactory(runner, root)
	cellDirectory := celldir.NewFilesystemAdapter(root)
	fork := usecase.ForkCellUseCase{
		Config:           configAdapter,
		Cells:            cells,
		SourceFactory:    providers,
		CellDirectory:    cellDirectory,
		ContainerFactory: providers,
		WorkspaceFactory: providers,
		IDs:              id.RandomGenerator{},
	}
	clean := usecase.CleanCellUseCase{
		Cells:            cells,
		SourceFactory:    providers,
		CellDirectory:    cellDirectory,
		ContainerFactory: providers,
		WorkspaceFactory: providers,
	}
	return Engine{
		Config:      configAdapter,
		CellViews:   cells,
		QueueViews:  cells,
		TicketViews: cells,
		Init: usecase.InitProjectUseCase{
			Config:     configAdapter,
			Cells:      cells,
			AgentHooks: agent.NewClaudeSettingsAdapter(filepath.Join(root, ".claude", "settings.json")),
		},
		Enqueue: usecase.EnqueueCellUseCase{
			Config: configAdapter,
			Cells:  cells,
			Files:  workspacefile.NewFilesystemAdapter(root),
			IDs:    id.RandomGenerator{},
		},
		Dequeue:     usecase.DequeueCellUseCase{Cells: cells},
		Start:       usecase.StartTicketUseCase{Cells: cells, Fork: fork},
		Fork:        fork,
		Clean:       clean,
		Done:        usecase.DoneTicketUseCase{Cells: cells, Clean: clean},
		Abandon:     usecase.AbandonTicketUseCase{Cells: cells},
		MarkPending: usecase.MarkCellPendingUseCase{Cells: cells},
		MarkReady:   usecase.MarkCellReadyUseCase{Cells: cells, NotificationFactory: providers},
		EnterCell:   usecase.EnterCellUseCase{Cells: cells, WorkspaceFactory: providers},
		EnterRoot:   usecase.EnterRootWorkspaceUseCase{Config: configAdapter, WorkspaceFactory: providers},
		Exit:        usecase.ExitWorkspaceUseCase{Config: configAdapter, WorkspaceFactory: providers},
		RunTicketCommand: usecase.RunTicketCommandUseCase{
			Cells:    cells,
			Commands: process.NewCellCommandAdapter(root, os.Stdin, os.Stdout, os.Stderr),
		},
	}
}
