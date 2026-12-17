package workflow

import "strings"

const (
	EnqueueWorkflowName      = "enqueue"
	DispatchWorkflowName     = "dispatch"
	DispatchTickWorkflowName = "dispatch-tick"
	TicketWorkflowName       = "ticket"

	EnqueueWorkflowID      = "enqueue"
	DispatchWorkflowID     = "dispatch"
	DispatchTickWorkflowID = "dispatch-tick"

	EventTicketEnqueued    = "ticket.enqueued"
	EventTicketStarted     = "ticket.started"
	EventTicketFinished    = "ticket.finished"
	EventDispatchRequested = "dispatch.requested"
	SignalInstruct         = "ticket.instruct"
	SignalWithdraw         = "ticket.withdraw"
	SignalNotPlanned       = "ticket.not-planned"
	ticketWorkflowIDPrefix = "ticket-"
)

func TicketWorkflowID(issue string) string {
	return ticketWorkflowIDPrefix + issue
}

func TicketIssue(workflowID string) (string, bool) {
	return strings.CutPrefix(workflowID, ticketWorkflowIDPrefix)
}
