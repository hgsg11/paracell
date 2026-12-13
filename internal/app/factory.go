package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/hgsg11/paracell/internal/engine/adapter/system"
	"github.com/hgsg11/paracell/internal/factory"
	"github.com/hgsg11/paracell/internal/factory/adapter/claude"
	"github.com/hgsg11/paracell/internal/factory/adapter/command"
	"github.com/hgsg11/paracell/internal/factory/adapter/githubpr"
	"github.com/hgsg11/paracell/internal/factory/adapter/githubproject"
	factoryconfig "github.com/hgsg11/paracell/internal/factory/config"
	"github.com/hgsg11/paracell/internal/factory/workflow"
	"go.temporal.io/sdk/client"
)

const (
	defaultFactoryAddress   = "localhost:7233"
	defaultFactoryNamespace = "default"
	defaultFactoryTaskQueue = "paracell-factory"
	envFactoryAddress       = "TEMPORAL_ADDRESS"
	envFactoryNamespace     = "TEMPORAL_NAMESPACE"
	envFactoryTaskQueue     = "PARACELL_FACTORY_TASK_QUEUE"
)

type FactoryConnection struct {
	Address   string
	Namespace string
	TaskQueue string
}

func resolveFactoryConnection(flags FactoryConnection, getenv func(string) string) FactoryConnection {
	return FactoryConnection{
		Address:   firstNonEmpty(flags.Address, getenv(envFactoryAddress), defaultFactoryAddress),
		Namespace: firstNonEmpty(flags.Namespace, getenv(envFactoryNamespace), defaultFactoryNamespace),
		TaskQueue: firstNonEmpty(flags.TaskQueue, getenv(envFactoryTaskQueue), defaultFactoryTaskQueue),
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func runFactory(ctx context.Context, root string, flags FactoryConnection, runner system.Runner) error {
	cfg, err := factoryconfig.Load(filepath.Join(root, factoryconfig.FileName))
	if err != nil {
		return err
	}
	connection := resolveFactoryConnection(flags, os.Getenv)
	temporalClient, err := client.Dial(client.Options{HostPort: connection.Address, Namespace: connection.Namespace})
	if err != nil {
		return fmt.Errorf("connect to Temporal at %s: %w", connection.Address, err)
	}
	defer temporalClient.Close()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	execRunner := command.ExecRunner{}
	factoryWorker, err := factory.NewWorker(ctx, temporalClient, factory.Options{
		TaskQueue: connection.TaskQueue,
		Settings: workflow.Settings{
			MaxImplementing:     cfg.Dispatch.MaxImplementing,
			Model:               cfg.Implement.Model,
			ReviewPollInterval:  cfg.Implement.ReviewPollInterval,
			FailurePollInterval: factoryconfig.FailurePollInterval,
		},
	}, factory.Ports{
		Paracell: NewEngineBridge(root, NewEngine(root, runner)),
		TicketTracker: githubproject.Adapter{
			Runner:        execRunner,
			Repository:    cfg.Tickets.Repository,
			Owner:         cfg.Tickets.Project.Owner,
			ProjectNumber: cfg.Tickets.Project.Number,
			StatusField:   cfg.Tickets.StatusField,
			Columns:       cfg.Tickets.Columns,
			FailureLabel:  cfg.Tickets.FailureLabel,
		},
		CodeReview: githubpr.Adapter{Runner: execRunner, Repository: cfg.Tickets.Repository},
		Agent:      claude.Adapter{Runner: execRunner, Root: root},
	})
	if err != nil {
		return err
	}
	interrupt := make(chan any)
	go func() {
		<-ctx.Done()
		close(interrupt)
	}()
	return factoryWorker.Run(interrupt)
}
