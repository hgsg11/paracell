package ticket

import "fmt"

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

func (r QueueReport) IsRejected() bool {
	return r.Result == QueueResultRejected
}

func (r QueueReport) IsDeferred() bool {
	return r.Result == QueueResultDeferred
}
