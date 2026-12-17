package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	factory "github.com/hgsg11/paracell/factory/internal"
	"github.com/hgsg11/paracell/factory/internal/adapter/claude"
	"github.com/hgsg11/paracell/factory/internal/adapter/command"
	"github.com/hgsg11/paracell/factory/internal/adapter/githubpr"
	"github.com/hgsg11/paracell/factory/internal/adapter/githubproject"
	"github.com/hgsg11/paracell/factory/internal/adapter/paracellcli"
	factoryconfig "github.com/hgsg11/paracell/factory/internal/config"
	"github.com/hgsg11/paracell/factory/internal/workflow"
	"go.temporal.io/sdk/client"
)

const (
	usage            = "usage: paracell-factory [--address <host:port>] [--namespace <namespace>] [--task-queue <task-queue>]"
	defaultAddress   = "localhost:7233"
	defaultNamespace = "default"
	defaultTaskQueue = "paracell-factory"
	envAddress       = "TEMPORAL_ADDRESS"
	envNamespace     = "TEMPORAL_NAMESPACE"
	envTaskQueue     = "PARACELL_FACTORY_TASK_QUEUE"
)

type Connection struct {
	Address   string
	Namespace string
	TaskQueue string
}

func main() {
	root, err := os.Getwd()
	if err == nil {
		err = run(context.Background(), os.Args[1:], root)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func parseConnection(args []string) (Connection, error) {
	if len(args)%2 != 0 {
		return Connection{}, errors.New(usage)
	}
	var flags Connection
	seen := map[string]bool{}
	for i := 0; i < len(args); i += 2 {
		option, value := args[i], args[i+1]
		if seen[option] || value == "" {
			return Connection{}, errors.New(usage)
		}
		seen[option] = true
		switch option {
		case "--address":
			flags.Address = value
		case "--namespace":
			flags.Namespace = value
		case "--task-queue":
			flags.TaskQueue = value
		default:
			return Connection{}, errors.New(usage)
		}
	}
	return flags, nil
}

func resolveConnection(flags Connection, getenv func(string) string) Connection {
	return Connection{
		Address:   firstNonEmpty(flags.Address, getenv(envAddress), defaultAddress),
		Namespace: firstNonEmpty(flags.Namespace, getenv(envNamespace), defaultNamespace),
		TaskQueue: firstNonEmpty(flags.TaskQueue, getenv(envTaskQueue), defaultTaskQueue),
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

func run(ctx context.Context, args []string, root string) error {
	flags, err := parseConnection(args)
	if err != nil {
		return err
	}
	cfg, err := factoryconfig.Load(filepath.Join(root, factoryconfig.FileName))
	if err != nil {
		return err
	}
	connection := resolveConnection(flags, os.Getenv)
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
		Paracell: paracellcli.Adapter{Runner: execRunner, Root: root},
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
