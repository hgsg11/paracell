package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hgsg11/paracell/internal/factory/adapter/command"
	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"github.com/hgsg11/paracell/internal/factory/port"
)

const (
	noPullRequestMessage = "no pull requests found"
	issueListLimit       = 1000
)

type Runner interface {
	Output(ctx context.Context, command command.Command) (string, error)
}

type Adapter struct {
	Runner       Runner
	Repository   string
	Authors      []string
	Labels       []string
	CreatedSince string
	FailedLabel  string
}

var _ port.TicketSourcePort = Adapter{}

type issueRecord struct {
	Number    int       `json:"number"`
	CreatedAt time.Time `json:"createdAt"`
	Labels    []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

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

func (a Adapter) SelectedIssues(ctx context.Context) (ticket.Issues, error) {
	authors := a.Authors
	if len(authors) == 0 {
		authors = []string{""}
	}
	var issues ticket.Issues
	seen := map[string]bool{}
	for _, author := range authors {
		output, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: a.issueListArgs(author)})
		if err != nil {
			return nil, fmt.Errorf("list issues of %s: %w", a.Repository, err)
		}
		var records []issueRecord
		if err := json.Unmarshal([]byte(output), &records); err != nil {
			return nil, fmt.Errorf("read issues of %s: %w", a.Repository, err)
		}
		if len(records) >= issueListLimit {
			return nil, fmt.Errorf("list issues of %s: %d or more issues match the selection; narrow tickets.select", a.Repository, issueListLimit)
		}
		for _, record := range records {
			number := strconv.Itoa(record.Number)
			if seen[number] {
				continue
			}
			seen[number] = true
			issues = append(issues, record.issue(number))
		}
	}
	return issues, nil
}

func (a Adapter) issueListArgs(author string) []string {
	args := []string{"issue", "list", "--repo", a.Repository, "--state", "open", "--limit", strconv.Itoa(issueListLimit), "--json", "number,labels,createdAt"}
	if author != "" {
		args = append(args, "--author", author)
	}
	for _, label := range a.Labels {
		args = append(args, "--label", label)
	}
	if a.CreatedSince != "" {
		args = append(args, "--search", "created:>="+a.CreatedSince)
	}
	return args
}

func (r issueRecord) issue(number string) ticket.Issue {
	labels := make([]string, 0, len(r.Labels))
	for _, label := range r.Labels {
		labels = append(labels, label.Name)
	}
	return ticket.Issue{Number: number, Labels: labels, CreatedAt: r.CreatedAt}
}

func (a Adapter) ReportQueueRejected(ctx context.Context, issue string, agentError string) error {
	body := ticket.AgentMarker + "\nparacell factory could not queue this ticket. Fix the ticket, remove the failed label, and it is queued again on the next run."
	if agentError != "" {
		body += "\n\nThe queue agent failed:\n\n```\n" + agentError + "\n```"
	}
	if err := a.comment(ctx, issue, body); err != nil {
		return err
	}
	if _, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: []string{"issue", "edit", issue, "--repo", a.Repository, "--add-label", a.FailedLabel}}); err != nil {
		return fmt.Errorf("label issue %s as %s: %w", issue, a.FailedLabel, err)
	}
	return nil
}

func (a Adapter) RequestHumanHelp(ctx context.Context, issue string, reason string) error {
	body := fmt.Sprintf("%s\nparacell factory needs a person to continue this ticket.\n\n```\n%s\n```\n\n"+
		"Retry it with `temporal workflow signal --workflow-id ticket-%s --name ticket.retry`, "+
		"or abandon it with `temporal workflow signal --workflow-id ticket-%s --name ticket.abandon`.",
		ticket.AgentMarker, reason, issue, issue)
	return a.comment(ctx, issue, body)
}

func (a Adapter) comment(ctx context.Context, issue string, body string) error {
	if _, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: []string{"issue", "comment", issue, "--repo", a.Repository, "--body-file", "-"}, Stdin: body}); err != nil {
		return fmt.Errorf("comment on issue %s: %w", issue, err)
	}
	return nil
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
