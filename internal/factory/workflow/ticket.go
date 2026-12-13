package workflow

import (
	"fmt"

	"github.com/google/uuid"
	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"github.com/hgsg11/paracell/internal/factory/port"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

var ticketStatusKey = temporal.NewSearchAttributeKeyKeyword(TicketStatusAttribute)

type ticketRun struct {
	settings     Settings
	ticket       ticket.Ticket
	workdir      string
	sessionID    string
	resumable    bool
	instructions []string
	started      workflow.ReceiveChannel
	instruct     workflow.ReceiveChannel
	withdraw     workflow.ReceiveChannel
	notPlanned   workflow.ReceiveChannel
}

func (w Workflows) Ticket(ctx workflow.Context, start port.Event) error {
	created, err := ticket.NewTicket(start.Issue)
	if err != nil {
		return err
	}
	run := &ticketRun{
		settings:   w.Settings,
		ticket:     created,
		started:    workflow.GetSignalChannel(ctx, EventTicketStarted),
		instruct:   workflow.GetSignalChannel(ctx, SignalInstruct),
		withdraw:   workflow.GetSignalChannel(ctx, SignalWithdraw),
		notPlanned: workflow.GetSignalChannel(ctx, SignalNotPlanned),
	}
	if err := workflow.SetQueryHandler(ctx, QueryTicketStatus, func() (string, error) {
		return string(run.ticket.Status()), nil
	}); err != nil {
		return err
	}
	if err := workflow.SideEffect(ctx, func(workflow.Context) any { return uuid.NewString() }).Get(&run.sessionID); err != nil {
		return err
	}
	if err := run.recordTransition(ctx); err != nil {
		return err
	}
	return run.runUntilFinished(ctx)
}

func (r *ticketRun) runUntilFinished(ctx workflow.Context) error {
	if err := r.waitForStart(ctx); err != nil {
		return err
	}
	for !r.ticket.Status().IsFinal() {
		var err error
		switch {
		case r.ticket.IsAbandonRequested():
			err = r.abandon(ctx)
		case r.ticket.Status() == ticket.StatusImplementing:
			err = r.implement(ctx)
		case r.ticket.Status() == ticket.StatusInReview:
			err = r.review(ctx)
		}
		if err != nil {
			return err
		}
	}
	return publish(ctx, EventTicketFinished, r.ticket.Issue())
}

func (r *ticketRun) waitForStart(ctx workflow.Context) error {
	var transition error
	selector := workflow.NewSelector(ctx)
	selector.AddReceive(r.started, func(channel workflow.ReceiveChannel, _ bool) {
		channel.Receive(ctx, nil)
		if transition = r.ticket.Start(); transition != nil {
			return
		}
		transition = r.recordTransition(ctx)
	})
	selector.AddReceive(r.withdraw, func(channel workflow.ReceiveChannel, _ bool) {
		channel.Receive(ctx, nil)
		if transition = r.drop(ctx); transition != nil {
			return
		}
		transition = r.recordStatus(ctx)
	})
	selector.AddReceive(r.notPlanned, func(channel workflow.ReceiveChannel, _ bool) {
		channel.Receive(ctx, nil)
		if transition = r.drop(ctx); transition != nil {
			return
		}
		transition = r.recordTransition(ctx)
	})
	selector.Select(ctx)
	return transition
}

func (r *ticketRun) drop(ctx workflow.Context) error {
	if err := workflow.ExecuteActivity(portContext(ctx), activities.DropTicket, r.ticket.Issue()).Get(ctx, nil); err != nil {
		return fmt.Errorf("dequeue issue %s: %w", r.ticket.Issue(), err)
	}
	return r.ticket.Drop()
}

func (r *ticketRun) implement(ctx workflow.Context) error {
	if r.workdir == "" {
		if err := workflow.ExecuteActivity(portContext(ctx), activities.TicketWorkdir, r.ticket.Issue()).Get(ctx, &r.workdir); err != nil {
			return fmt.Errorf("find the cell of issue %s: %w", r.ticket.Issue(), err)
		}
	}
	if err := r.runAgent(ctx, nil); err != nil {
		return err
	}
	if r.ticket.IsAbandonRequested() {
		return nil
	}
	var lookup port.PullRequestLookup
	if err := workflow.ExecuteActivity(portContext(ctx), activities.FindPullRequest, r.workdir).Get(ctx, &lookup); err != nil {
		return fmt.Errorf("find the pull request of issue %s: %w", r.ticket.Issue(), err)
	}
	if !lookup.Found {
		return fmt.Errorf("issue %s: the agent finished without opening a pull request", r.ticket.Issue())
	}
	if err := r.ticket.OpenReview(lookup.Number); err != nil {
		return err
	}
	return r.recordTransition(ctx)
}

func (r *ticketRun) review(ctx workflow.Context) error {
	instructed, err := r.waitForPoll(ctx)
	if err != nil || r.ticket.IsAbandonRequested() {
		return err
	}
	if instructed {
		return r.runAgent(ctx, nil)
	}
	var report port.PullRequestReport
	if err := workflow.ExecuteActivity(portContext(ctx), activities.PullRequestReport, r.ticket.PullRequest()).Get(ctx, &report); err != nil {
		return fmt.Errorf("read pull request %d of issue %s: %w", r.ticket.PullRequest(), r.ticket.Issue(), err)
	}
	state, err := ticket.NewPullRequestState(report.State)
	if err != nil {
		return fmt.Errorf("read pull request %d of issue %s: %w", r.ticket.PullRequest(), r.ticket.Issue(), err)
	}
	switch state {
	case ticket.PullRequestMerged:
		return r.complete(ctx)
	case ticket.PullRequestClosed:
		return r.ticket.RequestAbandon()
	default:
		return r.answerFeedback(ctx, r.ticket.UnhandledFeedback(report.Feedback))
	}
}

func (r *ticketRun) waitForPoll(ctx workflow.Context) (bool, error) {
	timerCtx, cancelTimer := workflow.WithCancel(ctx)
	defer cancelTimer()
	instructed := false
	var transition error
	selector := workflow.NewSelector(ctx)
	selector.AddFuture(workflow.NewTimer(timerCtx, r.settings.ReviewPollInterval), func(workflow.Future) {})
	selector.AddReceive(r.instruct, func(channel workflow.ReceiveChannel, _ bool) {
		r.receiveInstruction(ctx, channel)
		instructed = true
	})
	selector.AddReceive(r.notPlanned, func(channel workflow.ReceiveChannel, _ bool) {
		channel.Receive(ctx, nil)
		transition = r.ticket.RequestAbandon()
	})
	selector.Select(ctx)
	return instructed, transition
}

func (r *ticketRun) answerFeedback(ctx workflow.Context, feedback []ticket.Feedback) error {
	if len(feedback) == 0 {
		return nil
	}
	if err := r.runAgent(ctx, feedback); err != nil {
		return err
	}
	r.ticket.HandleFeedback(feedback)
	return nil
}

func (r *ticketRun) complete(ctx workflow.Context) error {
	if err := workflow.ExecuteActivity(portContext(ctx), activities.FinishTicket, r.ticket.Issue()).Get(ctx, nil); err != nil {
		return fmt.Errorf("finish issue %s: %w", r.ticket.Issue(), err)
	}
	if err := r.ticket.Complete(); err != nil {
		return err
	}
	return r.recordTransition(ctx)
}

func (r *ticketRun) abandon(ctx workflow.Context) error {
	var result ticket.AbandonResult
	if err := workflow.ExecuteActivity(portContext(ctx), activities.AbandonTicket, r.ticket.Issue()).Get(ctx, &result); err != nil {
		return fmt.Errorf("abandon issue %s: %w", r.ticket.Issue(), err)
	}
	if result.IsRejected() {
		if err := r.reportFailure(ctx, result.RejectedReason); err != nil {
			return err
		}
		return r.waitForFailureCleared(ctx)
	}
	if err := r.ticket.Abandon(); err != nil {
		return err
	}
	return r.recordTransition(ctx)
}

func (r *ticketRun) waitForFailureCleared(ctx workflow.Context) error {
	for {
		if err := workflow.Sleep(ctx, r.settings.FailurePollInterval); err != nil {
			return err
		}
		var labels ticket.Labels
		if err := workflow.ExecuteActivity(portContext(ctx), activities.IssueLabels, r.ticket.Issue()).Get(ctx, &labels); err != nil {
			return fmt.Errorf("read the labels of issue %s: %w", r.ticket.Issue(), err)
		}
		if !labels.Has(r.settings.FailureLabel) {
			return nil
		}
	}
}

func (r *ticketRun) runAgent(ctx workflow.Context, feedback []ticket.Feedback) error {
	for {
		agentCtx, cancelAgent := workflow.WithCancel(ctx)
		future := r.startAgent(agentCtx, feedback)
		r.resumable = true
		interrupted := false
		var transition error
		var agentErr error
		selector := workflow.NewSelector(ctx)
		selector.AddFuture(future, func(done workflow.Future) {
			agentErr = done.Get(ctx, nil)
		})
		selector.AddReceive(r.instruct, func(channel workflow.ReceiveChannel, _ bool) {
			r.receiveInstruction(ctx, channel)
			interrupted = true
			cancelAgent()
		})
		selector.AddReceive(r.notPlanned, func(channel workflow.ReceiveChannel, _ bool) {
			channel.Receive(ctx, nil)
			transition = r.ticket.RequestAbandon()
			interrupted = true
			cancelAgent()
		})
		selector.Select(ctx)
		cancelAgent()
		if interrupted {
			agentErr = future.Get(ctx, nil)
			if transition != nil || r.ticket.IsAbandonRequested() {
				return transition
			}
			if agentErr == nil || temporal.IsCanceledError(agentErr) {
				continue
			}
		}
		if agentErr != nil {
			return fmt.Errorf("agent for issue %s: %w", r.ticket.Issue(), agentErr)
		}
		r.instructions = nil
		return nil
	}
}

func (r *ticketRun) startAgent(ctx workflow.Context, feedback []ticket.Feedback) workflow.Future {
	if !r.resumable {
		return workflow.ExecuteActivity(agentContext(ctx), activities.Implement, port.ImplementRequest{
			Workdir: r.workdir, Issue: r.ticket.Issue(), Model: r.settings.Model, SessionID: r.sessionID,
		})
	}
	return workflow.ExecuteActivity(agentContext(ctx), activities.Resume, port.ResumeRequest{
		Workdir: r.workdir, Issue: r.ticket.Issue(), Model: r.settings.Model, SessionID: r.sessionID,
		Instructions: r.instructions, Feedback: feedback,
	})
}

func (r *ticketRun) receiveInstruction(ctx workflow.Context, channel workflow.ReceiveChannel) {
	var instruction string
	channel.Receive(ctx, &instruction)
	r.instructions = append(r.instructions, instruction)
}

func (r *ticketRun) reportFailure(ctx workflow.Context, message string) error {
	stage, err := r.settings.Columns.ColumnOf(r.ticket.Status())
	if err != nil {
		return fmt.Errorf("report the failure of issue %s: %w", r.ticket.Issue(), err)
	}
	if err := workflow.ExecuteActivity(portContext(ctx), activities.ReportFailure, r.ticket.Issue(), stage, message).Get(ctx, nil); err != nil {
		return fmt.Errorf("report the failure of issue %s: %w", r.ticket.Issue(), err)
	}
	return nil
}

func (r *ticketRun) recordTransition(ctx workflow.Context) error {
	if err := r.recordStatus(ctx); err != nil {
		return err
	}
	column, err := r.settings.Columns.ColumnOf(r.ticket.Status())
	if err != nil {
		return fmt.Errorf("show issue %s on the board: %w", r.ticket.Issue(), err)
	}
	if err := workflow.ExecuteActivity(portContext(ctx), activities.MoveCard, r.ticket.Issue(), column).Get(ctx, nil); err != nil {
		return fmt.Errorf("show issue %s as %s on the board: %w", r.ticket.Issue(), column, err)
	}
	return nil
}

func (r *ticketRun) recordStatus(ctx workflow.Context) error {
	if err := workflow.UpsertTypedSearchAttributes(ctx, ticketStatusKey.ValueSet(string(r.ticket.Status()))); err != nil {
		return fmt.Errorf("record status %s of issue %s: %w", r.ticket.Status(), r.ticket.Issue(), err)
	}
	return nil
}
