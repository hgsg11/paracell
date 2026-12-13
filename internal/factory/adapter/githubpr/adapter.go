package githubpr

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/hgsg11/paracell/internal/factory/adapter/command"
	"github.com/hgsg11/paracell/internal/factory/domain/port"
)

const noPullRequestMessage = "no pull requests found"

type Runner interface {
	Output(ctx context.Context, command command.Command) (string, error)
}

type Adapter struct {
	Runner     Runner
	Repository string
}

var _ port.CodeReviewPort = Adapter{}

type pullRequestRecord struct {
	Number int    `json:"number"`
	State  string `json:"state"`
}

func (a Adapter) FindPullRequest(ctx context.Context, workdir string) (port.PullRequestLookup, error) {
	output, err := a.Runner.Output(ctx, command.Command{Dir: workdir, Name: "gh", Args: []string{"pr", "view", "--json", "number"}})
	if err != nil {
		if strings.Contains(err.Error(), noPullRequestMessage) {
			return port.PullRequestLookup{}, nil
		}
		return port.PullRequestLookup{}, fmt.Errorf("find pull request of %s: %w", workdir, err)
	}
	var record pullRequestRecord
	if err := json.Unmarshal([]byte(output), &record); err != nil {
		return port.PullRequestLookup{}, fmt.Errorf("read pull request of %s: %w", workdir, err)
	}
	return port.PullRequestLookup{Found: true, Number: record.Number}, nil
}

func (a Adapter) PullRequestState(ctx context.Context, number int) (port.PullRequestState, error) {
	output, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: []string{"pr", "view", strconv.Itoa(number), "--repo", a.Repository, "--json", "state"}})
	if err != nil {
		return "", fmt.Errorf("view pull request %d: %w", number, err)
	}
	var record pullRequestRecord
	if err := json.Unmarshal([]byte(output), &record); err != nil {
		return "", fmt.Errorf("read pull request %d: %w", number, err)
	}
	state, err := port.NewPullRequestState(record.State)
	if err != nil {
		return "", fmt.Errorf("read pull request %d: %w", number, err)
	}
	return state, nil
}
