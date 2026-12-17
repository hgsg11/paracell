package githubproject

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hgsg11/paracell/factory/internal/adapter/command"
	"github.com/hgsg11/paracell/factory/internal/domain/port"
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

type Runner interface {
	Output(ctx context.Context, command command.Command) (string, error)
}

type Columns struct {
	planning     string
	ready        string
	queued       string
	implementing string
	inReview     string
	done         string
	notPlanned   string
}

func NewColumns(planning, ready, queued, implementing, inReview, done, notPlanned string) (Columns, error) {
	columns := Columns{
		planning:     strings.TrimSpace(planning),
		ready:        strings.TrimSpace(ready),
		queued:       strings.TrimSpace(queued),
		implementing: strings.TrimSpace(implementing),
		inReview:     strings.TrimSpace(inReview),
		done:         strings.TrimSpace(done),
		notPlanned:   strings.TrimSpace(notPlanned),
	}
	seen := map[string]bool{}
	for _, name := range []string{columns.planning, columns.ready, columns.queued, columns.implementing, columns.inReview, columns.done, columns.notPlanned} {
		if name == "" {
			return Columns{}, errors.New("board column names must not be empty")
		}
		if seen[name] {
			return Columns{}, fmt.Errorf("board column %q is used for more than one stage", name)
		}
		seen[name] = true
	}
	return columns, nil
}

type Adapter struct {
	Runner        Runner
	Repository    string
	Owner         string
	ProjectNumber int
	StatusField   string
	Columns       Columns
	FailureLabel  string
}

var _ port.TicketTrackerPort = Adapter{}

type issueState string

const (
	issueOpen               issueState = "open"
	issueClosed             issueState = "closed"
	issueClosedAsNotPlanned issueState = "closed-not-planned"
)

func newIssueState(state string, reason string) (issueState, error) {
	switch state {
	case "OPEN":
		return issueOpen, nil
	case "CLOSED":
		switch reason {
		case "NOT_PLANNED":
			return issueClosedAsNotPlanned, nil
		case "", "COMPLETED", "DUPLICATE":
			return issueClosed, nil
		}
		return "", fmt.Errorf("unknown reason %q for a closed issue", reason)
	default:
		return "", fmt.Errorf("unknown issue state %q", state)
	}
}

type boardIssue struct {
	number    string
	column    string
	state     issueState
	labels    []string
	createdAt time.Time
}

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

func (a Adapter) ReadyTickets(ctx context.Context, running []string) ([]string, error) {
	issues, err := a.boardIssues(ctx)
	if err != nil {
		return nil, err
	}
	var ready []boardIssue
	for _, issue := range issues {
		if issue.state == issueOpen && issue.column == a.Columns.ready && !slices.Contains(running, issue.number) && !a.isFailed(issue.labels) {
			ready = append(ready, issue)
		}
	}
	sort.SliceStable(ready, func(i, j int) bool {
		return ready[i].createdAt.Before(ready[j].createdAt)
	})
	numbers := make([]string, 0, len(ready))
	for _, issue := range ready {
		numbers = append(numbers, issue.number)
	}
	return numbers, nil
}

func (a Adapter) WaitingTickets(ctx context.Context, running []string) ([]string, error) {
	return a.runningInColumns(ctx, running, a.Columns.queued)
}

func (a Adapter) StartedTickets(ctx context.Context, running []string) ([]string, error) {
	return a.runningInColumns(ctx, running, a.Columns.implementing, a.Columns.inReview)
}

func (a Adapter) runningInColumns(ctx context.Context, running []string, columns ...string) ([]string, error) {
	issues, err := a.boardIssues(ctx)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, issue := range issues {
		if slices.Contains(running, issue.number) && slices.Contains(columns, issue.column) {
			found = append(found, issue.number)
		}
	}
	return found, nil
}

func (a Adapter) WithdrawnTickets(ctx context.Context, running []string) ([]string, error) {
	issues, err := a.boardIssues(ctx)
	if err != nil {
		return nil, err
	}
	var withdrawn []string
	for _, issue := range issues {
		if issue.state == issueOpen && slices.Contains(running, issue.number) && (issue.column == a.Columns.planning || issue.column == a.Columns.notPlanned) {
			withdrawn = append(withdrawn, issue.number)
		}
	}
	return withdrawn, nil
}

func (a Adapter) NotPlannedTickets(ctx context.Context, running []string) ([]string, error) {
	issues, err := a.boardIssues(ctx)
	if err != nil {
		return nil, err
	}
	var notPlanned []string
	for _, issue := range issues {
		if issue.state == issueClosedAsNotPlanned && slices.Contains(running, issue.number) && !a.isFailed(issue.labels) {
			notPlanned = append(notPlanned, issue.number)
		}
	}
	return notPlanned, nil
}

func (a Adapter) NotPlannedCards(ctx context.Context, running []string) ([]string, error) {
	issues, err := a.boardIssues(ctx)
	if err != nil {
		return nil, err
	}
	var notPlanned []string
	for _, issue := range issues {
		if issue.state == issueClosedAsNotPlanned && !slices.Contains(running, issue.number) && issue.column != a.Columns.done && issue.column != a.Columns.notPlanned {
			notPlanned = append(notPlanned, issue.number)
		}
	}
	return notPlanned, nil
}

func (a Adapter) HasFailure(ctx context.Context, issue string) (bool, error) {
	output, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: []string{"issue", "view", issue, "--repo", a.Repository, "--json", "labels"}})
	if err != nil {
		return false, fmt.Errorf("view issue %s: %w", issue, err)
	}
	var record struct {
		Labels []labelRecord `json:"labels"`
	}
	if err := json.Unmarshal([]byte(output), &record); err != nil {
		return false, fmt.Errorf("read issue %s: %w", issue, err)
	}
	return a.isFailed(labelNames(record.Labels)), nil
}

func (a Adapter) MarkQueued(ctx context.Context, issue string) error {
	return a.moveCard(ctx, issue, a.Columns.queued)
}

func (a Adapter) MarkImplementing(ctx context.Context, issue string) error {
	return a.moveCard(ctx, issue, a.Columns.implementing)
}

func (a Adapter) MarkInReview(ctx context.Context, issue string) error {
	return a.moveCard(ctx, issue, a.Columns.inReview)
}

func (a Adapter) MarkDone(ctx context.Context, issue string) error {
	return a.moveCard(ctx, issue, a.Columns.done)
}

func (a Adapter) MarkNotPlanned(ctx context.Context, issue string) error {
	return a.moveCard(ctx, issue, a.Columns.notPlanned)
}

func (a Adapter) ReportFailure(ctx context.Context, issue string, message string) error {
	read, err := a.readBoard(ctx)
	if err != nil {
		return err
	}
	item, found := read.item(issue)
	if !found {
		return fmt.Errorf("report the failure of issue %s: the issue is not on project %s/%d", issue, a.Owner, a.ProjectNumber)
	}
	if _, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: []string{"issue", "edit", issue, "--repo", a.Repository, "--add-label", a.FailureLabel}}); err != nil {
		return fmt.Errorf("label issue %s as %s: %w", issue, a.FailureLabel, err)
	}
	body := fmt.Sprintf("paracell factory stopped this ticket at %s.\n\n```\n%s\n```\n\n"+
		"Fix the issue and remove the `%s` label. The factory then tries again.",
		item.column(), message, a.FailureLabel)
	if _, err := a.Runner.Output(ctx, command.Command{Name: "gh", Args: []string{"issue", "comment", issue, "--repo", a.Repository, "--body-file", "-"}, Stdin: body}); err != nil {
		return fmt.Errorf("comment on issue %s: %w", issue, err)
	}
	return nil
}

func (a Adapter) isFailed(labels []string) bool {
	return a.FailureLabel != "" && slices.Contains(labels, a.FailureLabel)
}

func (a Adapter) boardIssues(ctx context.Context) ([]boardIssue, error) {
	read, err := a.readBoard(ctx)
	if err != nil {
		return nil, err
	}
	issues := make([]boardIssue, 0, len(read.items))
	for _, item := range read.items {
		issue, err := item.issue()
		if err != nil {
			return nil, fmt.Errorf("read issue %d on project %s/%d: %w", item.Content.Number, a.Owner, a.ProjectNumber, err)
		}
		issues = append(issues, issue)
	}
	return issues, nil
}

func (a Adapter) moveCard(ctx context.Context, issue string, column string) error {
	read, err := a.readBoard(ctx)
	if err != nil {
		return err
	}
	option, ok := read.options[column]
	if !ok {
		return fmt.Errorf("field %s of project %s/%d has no option %q", a.StatusField, a.Owner, a.ProjectNumber, column)
	}
	item, found := read.item(issue)
	if !found {
		return fmt.Errorf("the issue is not on project %s/%d", a.Owner, a.ProjectNumber)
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

func (a Adapter) readBoard(ctx context.Context) (board, error) {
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

func (a Adapter) readBoardPage(ctx context.Context, cursor string) (boardResponse, error) {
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

func (b board) item(issue string) (boardItemRecord, bool) {
	for _, item := range b.items {
		if strconv.Itoa(item.Content.Number) == issue {
			return item, true
		}
	}
	return boardItemRecord{}, false
}

func (r boardItemRecord) column() string {
	if r.Status == nil {
		return ""
	}
	return r.Status.Name
}

func (r boardItemRecord) issue() (boardIssue, error) {
	state, err := newIssueState(r.Content.State, r.Content.StateReason)
	if err != nil {
		return boardIssue{}, err
	}
	return boardIssue{
		number:    strconv.Itoa(r.Content.Number),
		column:    r.column(),
		state:     state,
		labels:    labelNames(r.Content.Labels.Nodes),
		createdAt: r.Content.CreatedAt,
	}, nil
}

func labelNames(records []labelRecord) []string {
	names := make([]string, 0, len(records))
	for _, record := range records {
		names = append(names, record.Name)
	}
	return names
}
