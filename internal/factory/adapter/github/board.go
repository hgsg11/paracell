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

const boardQuery = `query($owner: String!, $number: Int!, $field: String!, $cursor: String) {
  user(login: $owner) {
    projectV2(number: $number) {
      id
      field(name: $field) { ... on ProjectV2SingleSelectField { id options { id name } } }
      items(first: 100, after: $cursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          fieldValueByName(name: $field) { ... on ProjectV2ItemFieldSingleSelectValue { name } }
          content {
            ... on Issue {
              number
              createdAt
              state
              stateReason
              repository { nameWithOwner }
              labels(first: 100) { nodes { name } }
            }
          }
        }
      }
    }
  }
}`

const moveCardMutation = `mutation($project: ID!, $item: ID!, $field: ID!, $option: String!) {
  updateProjectV2ItemFieldValue(input: {projectId: $project, itemId: $item, fieldId: $field, value: {singleSelectOptionId: $option}}) {
    projectV2Item { id }
  }
}`

type BoardAdapter struct {
	Runner        Runner
	Repository    string
	Owner         string
	ProjectNumber int
	StatusField   string
	FailureLabel  string
}

var _ port.TicketBoardPort = BoardAdapter{}

type boardResponse struct {
	Data struct {
		User struct {
			ProjectV2 *struct {
				ID    string `json:"id"`
				Field *struct {
					ID      string `json:"id"`
					Options []struct {
						ID   string `json:"id"`
						Name string `json:"name"`
					} `json:"options"`
				} `json:"field"`
				Items struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []boardItemRecord `json:"nodes"`
				} `json:"items"`
			} `json:"projectV2"`
		} `json:"user"`
	} `json:"data"`
}

type boardItemRecord struct {
	ID     string `json:"id"`
	Status *struct {
		Name string `json:"name"`
	} `json:"fieldValueByName"`
	Content struct {
		Number      int       `json:"number"`
		CreatedAt   time.Time `json:"createdAt"`
		State       string    `json:"state"`
		StateReason string    `json:"stateReason"`
		Repository  struct {
			NameWithOwner string `json:"nameWithOwner"`
		} `json:"repository"`
		Labels struct {
			Nodes []labelRecord `json:"nodes"`
		} `json:"labels"`
	} `json:"content"`
}

type labelRecord struct {
	Name string `json:"name"`
}

type board struct {
	projectID string
	fieldID   string
	options   map[string]string
	items     []boardItemRecord
}

func (a BoardAdapter) BoardIssues(ctx context.Context) (ticket.Issues, error) {
	read, err := a.readBoard(ctx)
	if err != nil {
		return nil, err
	}
	var issues ticket.Issues
	for _, item := range read.items {
		issue, err := item.issue()
		if err != nil {
			return nil, fmt.Errorf("read issue %d on project %s/%d: %w", item.Content.Number, a.Owner, a.ProjectNumber, err)
		}
		issues = append(issues, issue)
	}
	return issues, nil
}

func (a BoardAdapter) IssueLabels(ctx context.Context, issue string) (ticket.Labels, error) {
	output, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: []string{"issue", "view", issue, "--repo", a.Repository, "--json", "labels"}})
	if err != nil {
		return nil, fmt.Errorf("view issue %s: %w", issue, err)
	}
	var record struct {
		Labels []labelRecord `json:"labels"`
	}
	if err := json.Unmarshal([]byte(output), &record); err != nil {
		return nil, fmt.Errorf("read issue %s: %w", issue, err)
	}
	return labelNames(record.Labels), nil
}

func (a BoardAdapter) MoveCard(ctx context.Context, issue string, column string) error {
	read, err := a.readBoard(ctx)
	if err != nil {
		return err
	}
	option, ok := read.options[column]
	if !ok {
		return fmt.Errorf("field %s of project %s/%d has no option %q", a.StatusField, a.Owner, a.ProjectNumber, column)
	}
	for _, item := range read.items {
		if strconv.Itoa(item.Content.Number) != issue {
			continue
		}
		if item.column() == column {
			return nil
		}
		args := []string{"api", "graphql", "-f", "query=" + moveCardMutation, "-f", "project=" + read.projectID, "-f", "item=" + item.ID, "-f", "field=" + read.fieldID, "-f", "option=" + option}
		if _, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: args}); err != nil {
			return fmt.Errorf("update field %s of project %s/%d: %w", a.StatusField, a.Owner, a.ProjectNumber, err)
		}
		return nil
	}
	return fmt.Errorf("the issue is not on project %s/%d", a.Owner, a.ProjectNumber)
}

func (a BoardAdapter) ReportFailure(ctx context.Context, issue string, stage string, message string) error {
	if _, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: []string{"issue", "edit", issue, "--repo", a.Repository, "--add-label", a.FailureLabel}}); err != nil {
		return fmt.Errorf("label issue %s as %s: %w", issue, a.FailureLabel, err)
	}
	body := fmt.Sprintf("%s\nparacell factory stopped this ticket at %s.\n\n```\n%s\n```\n\n"+
		"Fix the issue and remove the `%s` label. The factory then tries again.",
		ticket.AgentMarker, stage, message, a.FailureLabel)
	if _, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: []string{"issue", "comment", issue, "--repo", a.Repository, "--body-file", "-"}, Stdin: body}); err != nil {
		return fmt.Errorf("comment on issue %s: %w", issue, err)
	}
	return nil
}

func (a BoardAdapter) readBoard(ctx context.Context) (board, error) {
	read := board{options: map[string]string{}}
	cursor := ""
	for {
		page, err := a.readBoardPage(ctx, cursor)
		if err != nil {
			return board{}, err
		}
		project := page.Data.User.ProjectV2
		if project == nil {
			return board{}, fmt.Errorf("project %s/%d not found", a.Owner, a.ProjectNumber)
		}
		if project.Field == nil || project.Field.ID == "" {
			return board{}, fmt.Errorf("project %s/%d has no single select field %s", a.Owner, a.ProjectNumber, a.StatusField)
		}
		read.projectID = project.ID
		read.fieldID = project.Field.ID
		for _, option := range project.Field.Options {
			read.options[option.Name] = option.ID
		}
		for _, item := range project.Items.Nodes {
			if item.Content.Number != 0 && strings.EqualFold(item.Content.Repository.NameWithOwner, a.Repository) {
				read.items = append(read.items, item)
			}
		}
		if !project.Items.PageInfo.HasNextPage {
			return read, nil
		}
		cursor = project.Items.PageInfo.EndCursor
	}
}

func (a BoardAdapter) readBoardPage(ctx context.Context, cursor string) (boardResponse, error) {
	args := []string{"api", "graphql", "-f", "query=" + boardQuery, "-f", "owner=" + a.Owner, "-F", "number=" + strconv.Itoa(a.ProjectNumber), "-f", "field=" + a.StatusField}
	if cursor != "" {
		args = append(args, "-f", "cursor="+cursor)
	}
	output, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: args})
	if err != nil {
		return boardResponse{}, fmt.Errorf("read project %s/%d: %w", a.Owner, a.ProjectNumber, err)
	}
	var page boardResponse
	if err := json.Unmarshal([]byte(output), &page); err != nil {
		return boardResponse{}, fmt.Errorf("read project %s/%d: %w", a.Owner, a.ProjectNumber, err)
	}
	return page, nil
}

func (r boardItemRecord) column() string {
	if r.Status == nil {
		return ""
	}
	return r.Status.Name
}

func (r boardItemRecord) issue() (ticket.Issue, error) {
	state, err := ticket.NewIssueState(r.Content.State, r.Content.StateReason)
	if err != nil {
		return ticket.Issue{}, err
	}
	return ticket.Issue{
		Number:    strconv.Itoa(r.Content.Number),
		Column:    r.column(),
		State:     state,
		Labels:    labelNames(r.Content.Labels.Nodes),
		CreatedAt: r.Content.CreatedAt,
	}, nil
}

func labelNames(records []labelRecord) ticket.Labels {
	names := make(ticket.Labels, 0, len(records))
	for _, record := range records {
		names = append(names, record.Name)
	}
	return names
}
