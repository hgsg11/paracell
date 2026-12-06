package query

import "context"

const (
	QueueStateWaiting = "waiting"
	QueueStateRunning = "running"

	PlannedPathModify = "modify"
	PlannedPathCreate = "create"
)

type QueueView struct {
	Issue     string
	Title     string
	State     string
	BlockedBy []string
	Modify    []string
	Create    []string
}

type PlannedPathView struct {
	Kind  string
	Path  string
	Issue string
	Title string
}

// QueueViewQuery reads the Queue without changing it.
type QueueViewQuery interface {
	// ListQueueViews lists the unfinished entries in enqueue order.
	ListQueueViews(ctx context.Context) ([]QueueView, error)
	// ListPlannedPaths lists the declared paths that start with prefix, sorted
	// by path and then enqueue order.
	ListPlannedPaths(ctx context.Context, prefix string) ([]PlannedPathView, error)
}
