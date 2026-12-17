package activity

import (
	"context"
	"fmt"
	"time"

	"github.com/hgsg11/paracell/factory/internal/domain/port"
	"github.com/hgsg11/paracell/factory/internal/workflow/event"
	"github.com/hgsg11/paracell/factory/internal/workflow/execution"
	"go.temporal.io/sdk/activity"
)

type Activities struct {
	Paracell          port.ParacellPort
	TicketTracker     port.TicketTrackerPort
	CodeReview        port.CodeReviewPort
	Agent             port.AgentPort
	Events            event.Port
	Running           execution.RunningTicketsPort
	HeartbeatInterval time.Duration
}

func (a *Activities) StartTicket(ctx context.Context, issue string) error {
	return a.Paracell.StartTicket(ctx, issue)
}

func (a *Activities) TicketWorkdir(_ context.Context, issue string) (string, error) {
	return a.Paracell.TicketWorkdir(issue), nil
}

func (a *Activities) FinishTicket(ctx context.Context, issue string) error {
	return a.Paracell.FinishTicket(ctx, issue)
}

func (a *Activities) AbandonTicket(ctx context.Context, issue string) error {
	return a.Paracell.AbandonTicket(ctx, issue)
}

func (a *Activities) DropTicket(ctx context.Context, issue string) error {
	return a.Paracell.DropTicket(ctx, issue)
}

func (a *Activities) RunningTickets(ctx context.Context) ([]string, error) {
	return a.Running.RunningTickets(ctx)
}

func (a *Activities) ReadyTickets(ctx context.Context, running []string) ([]string, error) {
	return a.TicketTracker.ReadyTickets(ctx, running)
}

func (a *Activities) WaitingTickets(ctx context.Context, running []string) ([]string, error) {
	return a.TicketTracker.WaitingTickets(ctx, running)
}

func (a *Activities) StartedTickets(ctx context.Context, running []string) ([]string, error) {
	return a.TicketTracker.StartedTickets(ctx, running)
}

func (a *Activities) WithdrawnTickets(ctx context.Context, running []string) ([]string, error) {
	return a.TicketTracker.WithdrawnTickets(ctx, running)
}

func (a *Activities) NotPlannedTickets(ctx context.Context, running []string) ([]string, error) {
	return a.TicketTracker.NotPlannedTickets(ctx, running)
}

func (a *Activities) NotPlannedCards(ctx context.Context, running []string) ([]string, error) {
	return a.TicketTracker.NotPlannedCards(ctx, running)
}

func (a *Activities) HasFailure(ctx context.Context, issue string) (bool, error) {
	return a.TicketTracker.HasFailure(ctx, issue)
}

func (a *Activities) MarkQueued(ctx context.Context, issue string) error {
	return a.TicketTracker.MarkQueued(ctx, issue)
}

func (a *Activities) MarkImplementing(ctx context.Context, issue string) error {
	return a.TicketTracker.MarkImplementing(ctx, issue)
}

func (a *Activities) MarkInReview(ctx context.Context, issue string) error {
	return a.TicketTracker.MarkInReview(ctx, issue)
}

func (a *Activities) MarkDone(ctx context.Context, issue string) error {
	return a.TicketTracker.MarkDone(ctx, issue)
}

func (a *Activities) MarkNotPlanned(ctx context.Context, issue string) error {
	return a.TicketTracker.MarkNotPlanned(ctx, issue)
}

func (a *Activities) ReportFailure(ctx context.Context, issue string, message string) error {
	return a.TicketTracker.ReportFailure(ctx, issue, message)
}

func (a *Activities) FindPullRequest(ctx context.Context, workdir string) (port.PullRequestLookup, error) {
	return a.CodeReview.FindPullRequest(ctx, workdir)
}

func (a *Activities) PullRequestState(ctx context.Context, number int) (port.PullRequestState, error) {
	return a.CodeReview.PullRequestState(ctx, number)
}

func (a *Activities) QueueTicket(ctx context.Context, issue string) (port.QueueReport, error) {
	return whileHeartbeating(ctx, a.HeartbeatInterval, func(ctx context.Context) (port.QueueReport, error) {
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

func (a *Activities) Publish(ctx context.Context, deliveries []event.Delivery) error {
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
