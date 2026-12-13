package event

import "context"

type Port interface {
	Deliver(ctx context.Context, delivery Delivery) error
}

type Event struct {
	Name  string
	Issue string
}

type Delivery struct {
	WorkflowID   string
	WorkflowType string
	Signal       string
	Event        Event
}
