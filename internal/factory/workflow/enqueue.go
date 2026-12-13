package workflow

import (
	"errors"
	"fmt"
	"slices"

	"github.com/hgsg11/paracell/internal/factory/domain/port"
	"go.temporal.io/sdk/workflow"
)

func (w Workflows) Enqueue(ctx workflow.Context) error {
	var queued port.QueuedTickets
	if err := workflow.ExecuteActivity(portContext(ctx), activities.QueuedTickets).Get(ctx, &queued); err != nil {
		return err
	}
	registered := slices.Concat(queued.Waiting, queued.Started)
	var notPlannedCards []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.NotPlannedCards, registered).Get(ctx, &notPlannedCards); err != nil {
		return err
	}
	var notPlannedTickets []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.NotPlannedTickets, registered).Get(ctx, &notPlannedTickets); err != nil {
		return err
	}
	var withdrawnTickets []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.WithdrawnTickets, queued.Waiting).Get(ctx, &withdrawnTickets); err != nil {
		return err
	}
	var readyTickets []string
	if err := workflow.ExecuteActivity(portContext(ctx), activities.ReadyTickets, registered).Get(ctx, &readyTickets); err != nil {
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
	var queued port.QueuedTickets
	if err := workflow.ExecuteActivity(portContext(ctx), activities.QueuedTickets).Get(ctx, &queued); err != nil {
		return err
	}
	if slices.Contains(queued.Waiting, issue) || slices.Contains(queued.Started, issue) {
		return publish(ctx, EventTicketEnqueued, issue)
	}
	switch report.Result {
	case port.QueueResultDeferred:
		return nil
	case port.QueueResultRejected:
		return workflow.ExecuteActivity(portContext(ctx), activities.ReportFailure, issue, report.Message).Get(ctx, nil)
	default:
		return fmt.Errorf("queue issue %s: the agent reported queued but the engine has no ticket", issue)
	}
}
