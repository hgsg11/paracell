package workflow

import (
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"go.temporal.io/sdk/workflow"
)

func (w Workflows) Enqueue(ctx workflow.Context) error {
	var issues ticket.Issues
	if err := workflow.ExecuteActivity(portContext(ctx), activities.BoardIssues).Get(ctx, &issues); err != nil {
		return err
	}
	var registered ticket.RegisteredTickets
	if err := workflow.ExecuteActivity(portContext(ctx), activities.QueuedTickets).Get(ctx, &registered); err != nil {
		return err
	}
	columns := w.Settings.Columns
	var failures []error
	for _, issue := range issues.NotPlannedCards(registered, columns) {
		if err := workflow.ExecuteActivity(portContext(ctx), activities.MoveCard, issue, columns.NotPlanned()).Get(ctx, nil); err != nil {
			failures = append(failures, fmt.Errorf("show issue %s as %s on the board: %w", issue, columns.NotPlanned(), err))
		}
	}
	for _, issue := range issues.NotPlannedTickets(registered, w.Settings.FailureLabel) {
		if err := signalRunningTicket(ctx, SignalNotPlanned, issue); err != nil {
			failures = append(failures, err)
		}
	}
	for _, issue := range issues.WithdrawnTickets(registered, columns) {
		if err := signalRunningTicket(ctx, SignalWithdraw, issue); err != nil {
			failures = append(failures, err)
		}
	}
	for _, issue := range issues.QueueCandidates(registered, columns.Ready(), w.Settings.FailureLabel) {
		if err := w.enqueueIssue(ctx, issue.Number); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (w Workflows) enqueueIssue(ctx workflow.Context, issue string) error {
	var report ticket.QueueReport
	if err := workflow.ExecuteActivity(agentContext(ctx), activities.QueueTicket, issue).Get(ctx, &report); err != nil {
		return fmt.Errorf("queue issue %s: %w", issue, err)
	}
	var registered ticket.RegisteredTickets
	if err := workflow.ExecuteActivity(portContext(ctx), activities.QueuedTickets).Get(ctx, &registered); err != nil {
		return err
	}
	if registered.Contains(issue) {
		return publish(ctx, EventTicketEnqueued, issue)
	}
	if report.IsDeferred() {
		return nil
	}
	if report.IsRejected() {
		return workflow.ExecuteActivity(portContext(ctx), activities.ReportFailure, issue, w.Settings.Columns.Ready(), report.Message).Get(ctx, nil)
	}
	return fmt.Errorf("queue issue %s: the agent reported queued but the engine has no ticket", issue)
}
