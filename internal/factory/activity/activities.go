package activity

import (
	"context"
	"fmt"
	"time"

	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"github.com/hgsg11/paracell/internal/factory/port"
	"go.temporal.io/sdk/activity"
)

type Activities struct {
	Engine            port.EnginePort
	Board             port.TicketBoardPort
	Tickets           port.TicketSourcePort
	Agent             port.AgentPort
	Events            port.EventPort
	HeartbeatInterval time.Duration
}

func (a *Activities) QueuedTickets(ctx context.Context) (ticket.RegisteredTickets, error) {
	return a.Engine.QueuedTickets(ctx)
}

func (a *Activities) StartTicket(ctx context.Context, issue string) (ticket.StartResult, error) {
	return a.Engine.StartTicket(ctx, issue)
}

func (a *Activities) TicketWorkdir(ctx context.Context, issue string) (string, error) {
	return a.Engine.TicketWorkdir(ctx, issue)
}

func (a *Activities) FinishTicket(ctx context.Context, issue string) error {
	return a.Engine.FinishTicket(ctx, issue)
}

func (a *Activities) AbandonTicket(ctx context.Context, issue string) (ticket.AbandonResult, error) {
	return a.Engine.AbandonTicket(ctx, issue)
}

func (a *Activities) DropTicket(ctx context.Context, issue string) error {
	return a.Engine.DropTicket(ctx, issue)
}

func (a *Activities) BoardIssues(ctx context.Context) (ticket.Issues, error) {
	return a.Board.BoardIssues(ctx)
}

func (a *Activities) IssueLabels(ctx context.Context, issue string) (ticket.Labels, error) {
	return a.Board.IssueLabels(ctx, issue)
}

func (a *Activities) MoveCard(ctx context.Context, issue string, column string) error {
	return a.Board.MoveCard(ctx, issue, column)
}

func (a *Activities) ReportFailure(ctx context.Context, issue string, stage string, message string) error {
	return a.Board.ReportFailure(ctx, issue, stage, message)
}

func (a *Activities) FindPullRequest(ctx context.Context, workdir string) (port.PullRequestLookup, error) {
	return a.Tickets.FindPullRequest(ctx, workdir)
}

func (a *Activities) PullRequestReport(ctx context.Context, number int) (port.PullRequestReport, error) {
	return a.Tickets.PullRequestReport(ctx, number)
}

func (a *Activities) QueueTicket(ctx context.Context, issue string) (ticket.QueueReport, error) {
	return whileHeartbeating(ctx, a.HeartbeatInterval, func(ctx context.Context) (ticket.QueueReport, error) {
		return a.Agent.QueueTicket(ctx, issue)
	})
}

func (a *Activities) Implement(ctx context.Context, request port.ImplementRequest) error {
	request.Attempt = activity.GetInfo(ctx).Attempt
	_, err := whileHeartbeating(ctx, a.HeartbeatInterval, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, a.Agent.Implement(ctx, request)
	})
	return err
}

func (a *Activities) Resume(ctx context.Context, request port.ResumeRequest) error {
	_, err := whileHeartbeating(ctx, a.HeartbeatInterval, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, a.Agent.Resume(ctx, request)
	})
	return err
}

func (a *Activities) Publish(ctx context.Context, deliveries []port.Delivery) error {
	for _, delivery := range deliveries {
		if err := a.Events.Deliver(ctx, delivery); err != nil {
			return fmt.Errorf("deliver %s to %s: %w", delivery.Event.Name, delivery.WorkflowID, err)
		}
	}
	return nil
}

type agentOutcome[T any] struct {
	value T
	err   error
}

func whileHeartbeating[T any](ctx context.Context, interval time.Duration, run func(context.Context) (T, error)) (T, error) {
	done := make(chan agentOutcome[T], 1)
	go func() {
		value, err := run(ctx)
		done <- agentOutcome[T]{value: value, err: err}
	}()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case outcome := <-done:
			return outcome.value, outcome.err
		case <-ticker.C:
			activity.RecordHeartbeat(ctx)
		}
	}
}
