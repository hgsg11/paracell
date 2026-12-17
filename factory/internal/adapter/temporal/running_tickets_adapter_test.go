package temporal

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	commonpb "go.temporal.io/api/common/v1"
	workflowpb "go.temporal.io/api/workflow/v1"
	"go.temporal.io/api/workflowservice/v1"
)

type pagedLister struct {
	pages    []*workflowservice.ListWorkflowExecutionsResponse
	err      error
	requests []*workflowservice.ListWorkflowExecutionsRequest
}

func (l *pagedLister) ListWorkflow(_ context.Context, request *workflowservice.ListWorkflowExecutionsRequest) (*workflowservice.ListWorkflowExecutionsResponse, error) {
	l.requests = append(l.requests, request)
	if l.err != nil {
		return nil, l.err
	}
	page := l.pages[0]
	l.pages = l.pages[1:]
	return page, nil
}

func executions(nextPageToken string, workflowIDs ...string) *workflowservice.ListWorkflowExecutionsResponse {
	response := &workflowservice.ListWorkflowExecutionsResponse{NextPageToken: []byte(nextPageToken)}
	for _, id := range workflowIDs {
		response.Executions = append(response.Executions, &workflowpb.WorkflowExecutionInfo{Execution: &commonpb.WorkflowExecution{WorkflowId: id}})
	}
	return response
}

func TestRunningTickets_AC6_動いているticket_workflowのissue番号をすべてのページから返す(t *testing.T) {
	lister := &pagedLister{pages: []*workflowservice.ListWorkflowExecutionsResponse{
		executions("next", "ticket-3", "ticket-5"),
		executions("", "ticket-8"),
	}}
	adapter := RunningTicketsAdapter{Client: lister}

	issues, err := adapter.RunningTickets(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"3", "5", "8"}; !slices.Equal(issues, want) {
		t.Fatalf("issues = %v, want %v", issues, want)
	}
	if len(lister.requests) != 2 || string(lister.requests[1].NextPageToken) != "next" {
		t.Fatalf("requests = %+v, want the second page asked with the token", lister.requests)
	}
	for _, request := range lister.requests {
		if request.Query != `WorkflowType = "ticket" AND ExecutionStatus = "Running"` {
			t.Fatalf("query = %q, want running ticket workflows", request.Query)
		}
	}
}

func TestRunningTickets_AC6_一覧に失敗したらエラーを返す(t *testing.T) {
	failure := errors.New("visibility unavailable")
	adapter := RunningTicketsAdapter{Client: &pagedLister{err: failure}}

	_, err := adapter.RunningTickets(context.Background())

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "list running ticket workflows") {
		t.Fatalf("error = %v, want the list error with context", err)
	}
}

func TestRunningTickets_AC6_ticket_の付かないworkflow_IDがあればエラーを返す(t *testing.T) {
	lister := &pagedLister{pages: []*workflowservice.ListWorkflowExecutionsResponse{
		executions("", "ticket-3", "dispatch"),
	}}
	adapter := RunningTicketsAdapter{Client: lister}

	issues, err := adapter.RunningTickets(context.Background())

	if err == nil || !strings.Contains(err.Error(), `running ticket workflow "dispatch" has no "ticket-" prefix`) {
		t.Fatalf("error = %v, want the workflow ID without the ticket- prefix", err)
	}
	if issues != nil {
		t.Fatalf("issues = %v, want none with the error", issues)
	}
}
