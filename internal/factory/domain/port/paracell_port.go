package port

import (
	"context"
	"fmt"
)

type ParacellPort interface {
	QueuedTickets(ctx context.Context) (QueuedTickets, error)
	StartTicket(ctx context.Context, issue string) (StartResult, error)
	TicketWorkdir(ctx context.Context, issue string) (string, error)
	FinishTicket(ctx context.Context, issue string) error
	AbandonTicket(ctx context.Context, issue string) (AbandonResult, error)
	DropTicket(ctx context.Context, issue string) error
}

type QueuedTickets struct {
	Waiting []string
	Started []string
}

type StartResult string

const (
	StartResultStarted        StartResult = "started"
	StartResultWaiting        StartResult = "waiting"
	StartResultAlreadyStarted StartResult = "already-started"
)

func NewStartResult(value string) (StartResult, error) {
	switch result := StartResult(value); result {
	case StartResultStarted, StartResultWaiting, StartResultAlreadyStarted:
		return result, nil
	default:
		return "", fmt.Errorf("unknown start result %q", value)
	}
}

type AbandonResult struct {
	RejectedReason string
}
