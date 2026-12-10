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
	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"github.com/hgsg11/paracell/internal/factory/port"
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

var _ port.EnginePort = EngineBridge{}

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

func (b EngineBridge) QueuedTickets(ctx context.Context) (ticket.RegisteredTickets, error) {
	views, err := b.Tickets.ListTicketViews(ctx)
	if err != nil {
		return nil, err
	}
	var registered ticket.RegisteredTickets
	for _, view := range views {
		if view.HasTicket() {
			registered = append(registered, ticket.RegisteredTicket{Issue: view.Issue, Started: view.IsStarted()})
		}
	}
	return registered, nil
}

func (b EngineBridge) StartTicket(ctx context.Context, issue string) (ticket.StartResult, error) {
	output, err := b.Start.Execute(ctx, usecase.StartTicketInput{Issue: issue, Headless: true})
	if errors.Is(err, plan.ErrBlocked) {
		return ticket.StartResultWaiting, nil
	}
	if err != nil {
		return "", err
	}
	if !output.Started {
		return ticket.StartResultAlreadyStarted, nil
	}
	return ticket.StartResultStarted, nil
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

func (b EngineBridge) AbandonTicket(ctx context.Context, issue string) (ticket.AbandonResult, error) {
	err := b.Abandon.Execute(ctx, usecase.AbandonTicketInput{Issue: issue})
	if errors.Is(err, plan.ErrHasDependents) {
		return ticket.AbandonResult{RejectedReason: err.Error()}, nil
	}
	return ticket.AbandonResult{}, err
}

func (b EngineBridge) DropTicket(ctx context.Context, issue string) error {
	return b.Dequeue.Execute(ctx, usecase.DequeueCellInput{Issue: issue})
}
