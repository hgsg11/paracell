package port

import (
	"context"
	"fmt"
)

type AgentPort interface {
	QueueTicket(ctx context.Context, issue string) (QueueReport, error)
	Implement(ctx context.Context, request ImplementRequest) error
	Resume(ctx context.Context, request ResumeRequest) error
}

type QueueResult string

const (
	QueueResultQueued   QueueResult = "queued"
	QueueResultRejected QueueResult = "rejected"
	QueueResultDeferred QueueResult = "deferred"
)

func NewQueueResult(value string) (QueueResult, error) {
	switch result := QueueResult(value); result {
	case QueueResultQueued, QueueResultRejected, QueueResultDeferred:
		return result, nil
	default:
		return "", fmt.Errorf("unknown queue result %q", value)
	}
}

type QueueReport struct {
	Result  QueueResult
	Message string
}

type ImplementRequest struct {
	Workdir   string
	Issue     string
	Model     string
	SessionID string
	Attempt   int32
}

type ResumeRequest struct {
	Workdir      string
	Issue        string
	Model        string
	SessionID    string
	Instructions []string
}
