package temporal

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/factory/workflow/event"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

type WorkflowSignaler interface {
	SignalWorkflow(ctx context.Context, workflowID string, runID string, signalName string, arg any) error
	SignalWithStartWorkflow(ctx context.Context, workflowID string, signalName string, signalArg any,
		options client.StartWorkflowOptions, workflow any, workflowArgs ...any) (client.WorkflowRun, error)
}

type EventAdapter struct {
	Client    WorkflowSignaler
	TaskQueue string
}

var _ event.Port = EventAdapter{}

func (a EventAdapter) Deliver(ctx context.Context, delivery event.Delivery) error {
	if delivery.WorkflowType == "" {
		return a.signalRunning(ctx, delivery)
	}
	options := client.StartWorkflowOptions{ID: delivery.WorkflowID, TaskQueue: a.TaskQueue}
	if _, err := a.Client.SignalWithStartWorkflow(ctx, delivery.WorkflowID, delivery.Signal, delivery.Event, options, delivery.WorkflowType, delivery.Event); err != nil {
		return fmt.Errorf("signal-with-start %s with %s: %w", delivery.WorkflowID, delivery.Signal, err)
	}
	return nil
}

func (a EventAdapter) signalRunning(ctx context.Context, delivery event.Delivery) error {
	err := a.Client.SignalWorkflow(ctx, delivery.WorkflowID, "", delivery.Signal, delivery.Event)
	var notFound *serviceerror.NotFound
	if errors.As(err, &notFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("signal %s with %s: %w", delivery.WorkflowID, delivery.Signal, err)
	}
	return nil
}
