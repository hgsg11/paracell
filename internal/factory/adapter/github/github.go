package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/hgsg11/paracell/internal/factory/adapter/command"
	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"github.com/hgsg11/paracell/internal/factory/port"
)

const noPullRequestMessage = "no pull requests found"

type Runner interface {
	Output(ctx context.Context, command command.Command) (string, error)
}

type Adapter struct {
	Runner     Runner
	Repository string
}

var _ port.TicketSourcePort = Adapter{}

type pullRequestRecord struct {
	Number   int    `json:"number"`
	State    string `json:"state"`
	Comments []struct {
		ID     string `json:"id"`
		Body   string `json:"body"`
		Author struct {
			Login string `json:"login"`
		} `json:"author"`
	} `json:"comments"`
	Reviews []struct {
		ID     string `json:"id"`
		Body   string `json:"body"`
		State  string `json:"state"`
		Author struct {
			Login string `json:"login"`
		} `json:"author"`
	} `json:"reviews"`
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

func (a Adapter) PullRequestReport(ctx context.Context, number int) (port.PullRequestReport, error) {
	output, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: []string{"pr", "view", strconv.Itoa(number), "--repo", a.Repository, "--json", "state,comments,reviews"}})
	if err != nil {
		return port.PullRequestReport{}, fmt.Errorf("view pull request %d: %w", number, err)
	}
	var record pullRequestRecord
	if err := json.Unmarshal([]byte(output), &record); err != nil {
		return port.PullRequestReport{}, fmt.Errorf("read pull request %d: %w", number, err)
	}
	report := port.PullRequestReport{State: record.State}
	for _, comment := range record.Comments {
		report.Feedback = append(report.Feedback, ticket.Feedback{ID: comment.ID, Author: comment.Author.Login, Body: comment.Body})
	}
	for _, review := range record.Reviews {
		report.Feedback = append(report.Feedback, ticket.Feedback{ID: review.ID, Author: review.Author.Login, Body: strings.TrimSpace(review.State + "\n" + review.Body)})
	}
	return report, nil
}
