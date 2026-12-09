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
	retry        workflow.ReceiveChannel
	abandon      workflow.ReceiveChannel
}

func (w Workflows) Ticket(ctx workflow.Context, start port.Event) error {
	created, err := ticket.NewTicket(start.Issue)
	if err != nil {
		return err
	}
	run := &ticketRun{
		settings: w.Settings,
		ticket:   created,
		started:  workflow.GetSignalChannel(ctx, EventTicketStarted),
		instruct: workflow.GetSignalChannel(ctx, SignalInstruct),
		retry:    workflow.GetSignalChannel(ctx, SignalRetry),
		abandon:  workflow.GetSignalChannel(ctx, SignalAbandon),
	}
	if err := workflow.SetQueryHandler(ctx, QueryTicketStatus, func() (string, error) {
		return string(run.ticket.Status()), nil
	}); err != nil {
		return err
	}
	if err := workflow.SideEffect(ctx, func(workflow.Context) any { return uuid.NewString() }).Get(&run.sessionID); err != nil {
		return err
	}
	if err := run.recordStatus(ctx); err != nil {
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
		switch r.ticket.Status() {
		case ticket.StatusImplementing:
			err = r.implement(ctx)
		case ticket.StatusInReview:
			err = r.review(ctx)
		case ticket.StatusNeedsHuman:
			err = r.waitForHuman(ctx)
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
		transition = r.ticket.Start()
	})
	selector.AddReceive(r.abandon, func(channel workflow.ReceiveChannel, _ bool) {
		channel.Receive(ctx, nil)
		if err := workflow.ExecuteActivity(portContext(ctx), activities.DropTicket, r.ticket.Issue()).Get(ctx, nil); err != nil {
			transition = err
			return
		}
		transition = r.ticket.Drop()
	})
	selector.Select(ctx)
	if transition != nil {
		return transition
	}
	return r.recordStatus(ctx)
}

func (r *ticketRun) implement(ctx workflow.Context) error {
	if r.workdir == "" {
		if err := workflow.ExecuteActivity(portContext(ctx), activities.TicketWorkdir, r.ticket.Issue()).Get(ctx, &r.workdir); err != nil {
			return r.escalate(ctx, err.Error())
		}
	}
	if err := r.runAgent(ctx, nil); err != nil {
		return r.escalate(ctx, err.Error())
	}
	var lookup port.PullRequestLookup
	if err := workflow.ExecuteActivity(portContext(ctx), activities.FindPullRequest, r.workdir).Get(ctx, &lookup); err != nil {
		return r.escalate(ctx, err.Error())
	}
	if !lookup.Found {
		return r.escalate(ctx, "the agent finished without opening a pull request")
	}
	if err := r.ticket.OpenReview(lookup.Number); err != nil {
		return r.escalate(ctx, err.Error())
	}
	return r.recordStatus(ctx)
}

func (r *ticketRun) review(ctx workflow.Context) error {
	if r.waitForPoll(ctx) {
		if err := r.runAgent(ctx, nil); err != nil {
			return r.escalate(ctx, err.Error())
		}
		return nil
	}
	var report port.PullRequestReport
	if err := workflow.ExecuteActivity(portContext(ctx), activities.PullRequestReport, r.ticket.PullRequest()).Get(ctx, &report); err != nil {
		return r.escalate(ctx, err.Error())
	}
	state, err := ticket.NewPullRequestState(report.State)
	if err != nil {
		return r.escalate(ctx, err.Error())
	}
	switch state {
	case ticket.PullRequestMerged:
		return r.complete(ctx)
	case ticket.PullRequestClosed:
		return r.abandonTicket(ctx)
	default:
		return r.answerFeedback(ctx, r.ticket.UnhandledFeedback(report.Feedback))
	}
}

func (r *ticketRun) waitForPoll(ctx workflow.Context) bool {
	timerCtx, cancelTimer := workflow.WithCancel(ctx)
	defer cancelTimer()
	instructed := false
	selector := workflow.NewSelector(ctx)
	selector.AddFuture(workflow.NewTimer(timerCtx, r.settings.ReviewPollInterval), func(workflow.Future) {})
	selector.AddReceive(r.instruct, func(channel workflow.ReceiveChannel, _ bool) {
		r.receiveInstruction(ctx, channel)
		instructed = true
	})
	selector.Select(ctx)
	return instructed
}

func (r *ticketRun) answerFeedback(ctx workflow.Context, feedback []ticket.Feedback) error {
	if len(feedback) == 0 {
		return nil
	}
	if err := r.runAgent(ctx, feedback); err != nil {
		return r.escalate(ctx, err.Error())
	}
	r.ticket.HandleFeedback(feedback)
	return nil
}

func (r *ticketRun) complete(ctx workflow.Context) error {
	if err := workflow.ExecuteActivity(portContext(ctx), activities.FinishTicket, r.ticket.Issue()).Get(ctx, nil); err != nil {
		return r.escalate(ctx, err.Error())
	}
	if err := r.ticket.Complete(); err != nil {
		return err
	}
	return r.recordStatus(ctx)
}

func (r *ticketRun) abandonTicket(ctx workflow.Context) error {
	var result ticket.AbandonResult
	if err := workflow.ExecuteActivity(portContext(ctx), activities.AbandonTicket, r.ticket.Issue()).Get(ctx, &result); err != nil {
		return r.handOverToHuman(ctx, err.Error())
	}
	if result.IsRejected() {
		return r.handOverToHuman(ctx, result.RejectedReason)
	}
	if err := r.ticket.Abandon(); err != nil {
		return err
	}
	return r.recordStatus(ctx)
}

func (r *ticketRun) waitForHuman(ctx workflow.Context) error {
	var transition error
	selector := workflow.NewSelector(ctx)
	selector.AddReceive(r.retry, func(channel workflow.ReceiveChannel, _ bool) {
		channel.Receive(ctx, nil)
		if transition = r.ticket.Retry(); transition != nil {
			return
		}
		transition = r.recordStatus(ctx)
	})
	selector.AddReceive(r.abandon, func(channel workflow.ReceiveChannel, _ bool) {
		channel.Receive(ctx, nil)
		transition = r.abandonTicket(ctx)
	})
	selector.AddReceive(r.instruct, func(channel workflow.ReceiveChannel, _ bool) {
		r.receiveInstruction(ctx, channel)
	})
	selector.Select(ctx)
	return transition
}

func (r *ticketRun) runAgent(ctx workflow.Context, feedback []ticket.Feedback) error {
	attempts := ticket.AgentAttempts{}
	for {
		agentCtx, cancelAgent := workflow.WithCancel(agentContext(ctx))
		future := r.startAgent(agentCtx, feedback)
		r.resumable = true
		interrupted := false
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
		selector.Select(ctx)
		cancelAgent()
		if interrupted {
			agentErr = future.Get(ctx, nil)
			if agentErr == nil || temporal.IsCanceledError(agentErr) {
				continue
			}
		}
		if agentErr == nil {
			r.instructions = nil
			return nil
		}
		if attempts = attempts.Fail(); attempts.IsExhausted() {
			return agentErr
		}
	}
}

func (r *ticketRun) startAgent(ctx workflow.Context, feedback []ticket.Feedback) workflow.Future {
	if !r.resumable {
		return workflow.ExecuteActivity(ctx, activities.Implement, port.ImplementRequest{
			Workdir: r.workdir, Issue: r.ticket.Issue(), Model: r.settings.Model, SessionID: r.sessionID,
		})
	}
	return workflow.ExecuteActivity(ctx, activities.Resume, port.ResumeRequest{
		Workdir: r.workdir, Issue: r.ticket.Issue(), Model: r.settings.Model, SessionID: r.sessionID,
		Instructions: r.instructions, Feedback: feedback,
	})
}

func (r *ticketRun) receiveInstruction(ctx workflow.Context, channel workflow.ReceiveChannel) {
	var instruction string
	channel.Receive(ctx, &instruction)
	r.instructions = append(r.instructions, instruction)
}

func (r *ticketRun) handOverToHuman(ctx workflow.Context, reason string) error {
	if r.ticket.CanEscalate() {
		return r.escalate(ctx, reason)
	}
	return r.requestHumanHelp(ctx, reason)
}

func (r *ticketRun) escalate(ctx workflow.Context, reason string) error {
	if err := r.ticket.Escalate(); err != nil {
		return err
	}
	if err := r.recordStatus(ctx); err != nil {
		return err
	}
	return r.requestHumanHelp(ctx, reason)
}

func (r *ticketRun) requestHumanHelp(ctx workflow.Context, reason string) error {
	if err := workflow.ExecuteActivity(portContext(ctx), activities.RequestHumanHelp, r.ticket.Issue(), reason).Get(ctx, nil); err != nil {
		return fmt.Errorf("ask for help on issue %s: %w", r.ticket.Issue(), err)
	}
	return nil
}

func (r *ticketRun) recordStatus(ctx workflow.Context) error {
	if err := workflow.UpsertTypedSearchAttributes(ctx, ticketStatusKey.ValueSet(string(r.ticket.Status()))); err != nil {
		return fmt.Errorf("record status %s of issue %s: %w", r.ticket.Status(), r.ticket.Issue(), err)
	}
	return nil
}
