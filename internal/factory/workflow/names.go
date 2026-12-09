package workflow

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
	SignalRetry            = "ticket.retry"
	SignalAbandon          = "ticket.abandon"
	QueryTicketStatus      = "status"
	TicketStatusAttribute  = "TicketStatus"
	ticketWorkflowIDPrefix = "ticket-"
)

func TicketWorkflowID(issue string) string {
	return ticketWorkflowIDPrefix + issue
}
