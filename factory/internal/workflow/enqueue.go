package workflow

import (
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/factory/internal/domain/port"
	"go.temporal.io/sdk/workflow"
)

func (w Workflows) Enqueue(ctx workflow.Context) error {
	var running []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.RunningTickets).Get(ctx, &running); err != nil {
		return err
	}
	var notPlannedCards []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.NotPlannedCards, running).Get(ctx, &notPlannedCards); err != nil {
		return err
	}
	var notPlannedTickets []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.NotPlannedTickets, running).Get(ctx, &notPlannedTickets); err != nil {
		return err
	}
	var withdrawnTickets []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.WithdrawnTickets, running).Get(ctx, &withdrawnTickets); err != nil {
		return err
	}
	var readyTickets []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.ReadyTickets, running).Get(ctx, &readyTickets); err != nil {
		return err
	}
	var failures []error
	for _, issue := range notPlannedCards {
		if err := workflow.ExecuteActivity(portContext(ctx), activities.MarkNotPlanned, issue).Get(ctx, nil); err != nil {
			failures = append(failures, fmt.Errorf("mark issue %s as not planned on the board: %w", issue, err))
		}
	}
	for _, issue := range notPlannedTickets {
		if err := signalRunningTicket(ctx, SignalNotPlanned, issue); err != nil {
			failures = append(failures, err)
		}
	}
	for _, issue := range withdrawnTickets {
		if err := signalRunningTicket(ctx, SignalWithdraw, issue); err != nil {
			failures = append(failures, err)
		}
	}
	for _, issue := range readyTickets {
		if err := w.enqueueIssue(ctx, issue); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (w Workflows) enqueueIssue(ctx workflow.Context, issue string) error {
	var report port.QueueReport
	if err := workflow.ExecuteActivity(agentContext(ctx), activities.QueueTicket, issue).Get(ctx, &report); err != nil {
		return fmt.Errorf("queue issue %s: %w", issue, err)
	}
	switch report.Result {
	case port.QueueResultQueued:
		return publish(ctx, EventTicketEnqueued, issue)
	case port.QueueResultRejected:
		return workflow.ExecuteActivity(portContext(ctx), activities.ReportFailure, issue, report.Message).Get(ctx, nil)
	case port.QueueResultDeferred:
		return nil
	default:
		return fmt.Errorf("queue issue %s: unknown queue result %q", issue, report.Result)
	}
}
