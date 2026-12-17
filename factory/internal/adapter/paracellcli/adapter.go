package paracellcli

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/hgsg11/paracell/factory/internal/adapter/command"
	"github.com/hgsg11/paracell/factory/internal/domain/port"
)

type Runner interface {
	Output(ctx context.Context, command command.Command) (string, error)
}

type Adapter struct {
	Runner Runner
	Root   string
}

var _ port.ParacellPort = Adapter{}

func (a Adapter) StartTicket(ctx context.Context, issue string) error {
	return a.run(ctx, "start issue "+issue, "start", issue, "--headless")
}

func (a Adapter) TicketWorkdir(issue string) string {
	return filepath.Join(a.Root, ".paracell", "cells", issue)
}

func (a Adapter) FinishTicket(ctx context.Context, issue string) error {
	return a.run(ctx, "finish issue "+issue, "done", issue)
}

func (a Adapter) AbandonTicket(ctx context.Context, issue string) error {
	return a.run(ctx, "abandon issue "+issue, "abandon", issue)
}

func (a Adapter) DropTicket(ctx context.Context, issue string) error {
	return a.run(ctx, "dequeue issue "+issue, "dequeue", issue)
}

func (a Adapter) run(ctx context.Context, purpose string, args ...string) error {
	if _, err := a.Runner.Output(ctx, command.Command{Dir: a.Root, Name: "paracell", Args: args}); err != nil {
		return fmt.Errorf("%s: %w", purpose, err)
	}
	return nil
}
