package port

import (
	"context"
	"fmt"
)

type CodeReviewPort interface {
	FindPullRequest(ctx context.Context, workdir string) (PullRequestLookup, error)
	PullRequestState(ctx context.Context, number int) (PullRequestState, error)
}

type PullRequestLookup struct {
	Found  bool
	Number int
}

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
