package ticket

import "fmt"

type PullRequestState string

const (
	PullRequestOpen   PullRequestState = "OPEN"
	PullRequestMerged PullRequestState = "MERGED"
	PullRequestClosed PullRequestState = "CLOSED"
)

func NewPullRequestState(value string) (PullRequestState, error) {
	switch state := PullRequestState(value); state {
	case PullRequestOpen, PullRequestMerged, PullRequestClosed:
		return state, nil
	default:
		return "", fmt.Errorf("unknown pull request state %q", value)
	}
}
