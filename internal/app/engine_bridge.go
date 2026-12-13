package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/plan"
	"github.com/hgsg11/paracell/internal/engine/query"
	"github.com/hgsg11/paracell/internal/engine/usecase"
	"github.com/hgsg11/paracell/internal/factory/domain/port"
)

type ticketStarter interface {
	Execute(ctx context.Context, input usecase.StartTicketInput) (usecase.StartTicketOutput, error)
}

type ticketFinisher interface {
	Execute(ctx context.Context, input usecase.DoneTicketInput) error
}

type ticketAbandoner interface {
	Execute(ctx context.Context, input usecase.AbandonTicketInput) error
}

type ticketDequeuer interface {
	Execute(ctx context.Context, input usecase.DequeueCellInput) error
}

type EngineBridge struct {
	Root    string
	Tickets query.TicketViewQuery
	Start   ticketStarter
	Finish  ticketFinisher
	Abandon ticketAbandoner
	Dequeue ticketDequeuer
}

var _ port.ParacellPort = EngineBridge{}

func NewEngineBridge(root string, engine Engine) EngineBridge {
	return EngineBridge{
		Root:    root,
		Tickets: engine.TicketViews,
		Start:   engine.Start,
		Finish:  engine.Done,
		Abandon: engine.Abandon,
		Dequeue: engine.Dequeue,
	}
}

func (b EngineBridge) QueuedTickets(ctx context.Context) (port.QueuedTickets, error) {
	views, err := b.Tickets.ListTicketViews(ctx)
	if err != nil {
		return port.QueuedTickets{}, err
	}
	var queued port.QueuedTickets
	for _, view := range views {
		if !view.HasTicket() {
			continue
		}
		if view.IsStarted() {
			queued.Started = append(queued.Started, view.Issue)
		} else {
			queued.Waiting = append(queued.Waiting, view.Issue)
		}
	}
	return queued, nil
}

func (b EngineBridge) StartTicket(ctx context.Context, issue string) (port.StartResult, error) {
	output, err := b.Start.Execute(ctx, usecase.StartTicketInput{Issue: issue, Headless: true})
	if errors.Is(err, plan.ErrBlocked) {
		return port.StartResultWaiting, nil
	}
	if err != nil {
		return "", err
	}
	if !output.Started {
		return port.StartResultAlreadyStarted, nil
	}
	return port.StartResultStarted, nil
}

func (b EngineBridge) TicketWorkdir(ctx context.Context, issue string) (string, error) {
	views, err := b.Tickets.ListTicketViews(ctx)
	if err != nil {
		return "", err
	}
	for _, view := range views {
		if view.Issue == issue && view.IsStarted() {
			return filepath.Join(b.Root, view.Cell.Directory), nil
		}
	}
	return "", fmt.Errorf("cell of issue %s: %w", issue, domain.ErrNotFound)
}

func (b EngineBridge) FinishTicket(ctx context.Context, issue string) error {
	return b.Finish.Execute(ctx, usecase.DoneTicketInput{Issue: issue})
}

func (b EngineBridge) AbandonTicket(ctx context.Context, issue string) (port.AbandonResult, error) {
	err := b.Abandon.Execute(ctx, usecase.AbandonTicketInput{Issue: issue})
	if errors.Is(err, plan.ErrHasDependents) {
		return port.AbandonResult{RejectedReason: err.Error()}, nil
	}
	return port.AbandonResult{}, err
}

func (b EngineBridge) DropTicket(ctx context.Context, issue string) error {
	return b.Dequeue.Execute(ctx, usecase.DequeueCellInput{Issue: issue})
}
