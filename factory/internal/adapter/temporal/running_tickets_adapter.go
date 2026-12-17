package temporal

import (
	"context"
	"fmt"

	factoryworkflow "github.com/hgsg11/paracell/factory/internal/workflow"
	"github.com/hgsg11/paracell/factory/internal/workflow/execution"
	"go.temporal.io/api/workflowservice/v1"
)

type WorkflowLister interface {
	ListWorkflow(ctx context.Context, request *workflowservice.ListWorkflowExecutionsRequest) (*workflowservice.ListWorkflowExecutionsResponse, error)
}

type RunningTicketsAdapter struct {
	Client WorkflowLister
}

var _ execution.RunningTicketsPort = RunningTicketsAdapter{}

func (a RunningTicketsAdapter) RunningTickets(ctx context.Context) ([]string, error) {
	query := fmt.Sprintf("WorkflowType = %q AND ExecutionStatus = \"Running\"", factoryworkflow.TicketWorkflowName)
	var issues []string
	var pageToken []byte
	for {
		response, err := a.Client.ListWorkflow(ctx, &workflowservice.ListWorkflowExecutionsRequest{Query: query, NextPageToken: pageToken})
		if err != nil {
			return nil, fmt.Errorf("list running %s workflows: %w", factoryworkflow.TicketWorkflowName, err)
		}
		for _, info := range response.GetExecutions() {
			id := info.GetExecution().GetWorkflowId()
			issue, ok := factoryworkflow.TicketIssue(id)
			if !ok {
				return nil, fmt.Errorf("running %s workflow %q has no %q prefix", factoryworkflow.TicketWorkflowName, id, factoryworkflow.TicketWorkflowID(""))
			}
			issues = append(issues, issue)
		}
		pageToken = response.GetNextPageToken()
		if len(pageToken) == 0 {
			return issues, nil
		}
	}
}
