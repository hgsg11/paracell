package ticket

import "fmt"

type IssueState string

const (
	IssueOpen               IssueState = "open"
	IssueClosed             IssueState = "closed"
	IssueClosedAsNotPlanned IssueState = "closed-not-planned"
)

func NewIssueState(state string, reason string) (IssueState, error) {
	switch state {
	case "OPEN":
		return IssueOpen, nil
	case "CLOSED":
		switch reason {
		case "NOT_PLANNED":
			return IssueClosedAsNotPlanned, nil
		case "", "COMPLETED", "DUPLICATE":
			return IssueClosed, nil
		}
		return "", fmt.Errorf("unknown reason %q for a closed issue", reason)
	default:
		return "", fmt.Errorf("unknown issue state %q", state)
	}
}
