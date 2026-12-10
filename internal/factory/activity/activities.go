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

func (a *Activities) SelectedIssues(ctx context.Context) (ticket.Issues, error) {
	return a.Tickets.SelectedIssues(ctx)
}

func (a *Activities) ReportQueueRejected(ctx context.Context, issue string, agentError string) error {
	return a.Tickets.ReportQueueRejected(ctx, issue, agentError)
}

func (a *Activities) RequestHumanHelp(ctx context.Context, issue string, reason string) error {
	return a.Tickets.RequestHumanHelp(ctx, issue, reason)
}

func (a *Activities) FindPullRequest(ctx context.Context, workdir string) (port.PullRequestLookup, error) {
	return a.Tickets.FindPullRequest(ctx, workdir)
}

func (a *Activities) PullRequestReport(ctx context.Context, number int) (port.PullRequestReport, error) {
	return a.Tickets.PullRequestReport(ctx, number)
}

func (a *Activities) QueueTicket(ctx context.Context, issue string) error {
	return a.whileHeartbeating(ctx, func(ctx context.Context) error {
		return a.Agent.QueueTicket(ctx, issue)
	})
}

func (a *Activities) Implement(ctx context.Context, request port.ImplementRequest) error {
	return a.whileHeartbeating(ctx, func(ctx context.Context) error {
		return a.Agent.Implement(ctx, request)
	})
}

func (a *Activities) Resume(ctx context.Context, request port.ResumeRequest) error {
	return a.whileHeartbeating(ctx, func(ctx context.Context) error {
		return a.Agent.Resume(ctx, request)
	})
}

func (a *Activities) Publish(ctx context.Context, deliveries []port.Delivery) error {
	for _, delivery := range deliveries {
		if err := a.Events.Deliver(ctx, delivery); err != nil {
			return fmt.Errorf("deliver %s to %s: %w", delivery.Event.Name, delivery.WorkflowID, err)
		}
	}
	return nil
}

func (a *Activities) whileHeartbeating(ctx context.Context, run func(context.Context) error) error {
	done := make(chan error, 1)
	go func() { done <- run(ctx) }()
	ticker := time.NewTicker(a.HeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-ticker.C:
			activity.RecordHeartbeat(ctx)
		}
	}
}
