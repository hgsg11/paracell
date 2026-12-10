package ticket

import "fmt"

type StartResult string

const (
	StartResultStarted        StartResult = "started"
	StartResultWaiting        StartResult = "waiting"
	StartResultAlreadyStarted StartResult = "already-started"
)

func NewStartResult(value string) (StartResult, error) {
	switch result := StartResult(value); result {
	case StartResultStarted, StartResultWaiting, StartResultAlreadyStarted:
		return result, nil
	default:
		return "", fmt.Errorf("unknown start result %q", value)
	}
}

func (r StartResult) HasCell() bool {
	return r == StartResultStarted || r == StartResultAlreadyStarted
}
