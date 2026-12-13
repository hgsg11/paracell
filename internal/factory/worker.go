package factory

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hgsg11/paracell/internal/factory/activity"
	temporaladapter "github.com/hgsg11/paracell/internal/factory/adapter/temporal"
	"github.com/hgsg11/paracell/internal/factory/port"
	factoryworkflow "github.com/hgsg11/paracell/internal/factory/workflow"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/operatorservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

const (
	EnqueueScheduleID  = "paracell-enqueue"
	DispatchScheduleID = "paracell-dispatch"
	enqueueEvery       = 5 * time.Minute
	dispatchEvery      = time.Hour
	heartbeatInterval  = 10 * time.Second
)

type Options struct {
	Namespace string
	TaskQueue string
	Settings  factoryworkflow.Settings
}

type Ports struct {
	Engine  port.EnginePort
	Board   port.TicketBoardPort
	Tickets port.TicketSourcePort
	Agent   port.AgentPort
}

func NewWorker(ctx context.Context, c client.Client, options Options, ports Ports) (worker.Worker, error) {
	if err := ensureTicketStatusAttribute(ctx, c.OperatorService(), options.Namespace); err != nil {
		return nil, err
	}
	w := worker.New(c, options.TaskQueue, worker.Options{})
	flows := factoryworkflow.Workflows{Settings: options.Settings}
	w.RegisterWorkflowWithOptions(flows.Enqueue, workflow.RegisterOptions{Name: factoryworkflow.EnqueueWorkflowName})
	w.RegisterWorkflowWithOptions(flows.Dispatch, workflow.RegisterOptions{Name: factoryworkflow.DispatchWorkflowName})
	w.RegisterWorkflowWithOptions(flows.DispatchTick, workflow.RegisterOptions{Name: factoryworkflow.DispatchTickWorkflowName})
	w.RegisterWorkflowWithOptions(flows.Ticket, workflow.RegisterOptions{Name: factoryworkflow.TicketWorkflowName})
	w.RegisterActivity(&activity.Activities{
		Engine:            ports.Engine,
		Board:             ports.Board,
		Tickets:           ports.Tickets,
		Agent:             ports.Agent,
		Events:            temporaladapter.EventAdapter{Client: c, TaskQueue: options.TaskQueue},
		HeartbeatInterval: heartbeatInterval,
	})
	if err := ensureSchedules(ctx, c.ScheduleClient(), options.TaskQueue); err != nil {
		return nil, err
	}
	return w, nil
}

func ensureTicketStatusAttribute(ctx context.Context, operator operatorservice.OperatorServiceClient, namespace string) error {
	listed, err := operator.ListSearchAttributes(ctx, &operatorservice.ListSearchAttributesRequest{Namespace: namespace})
	if err != nil {
		return fmt.Errorf("list search attributes of namespace %s: %w", namespace, err)
	}
	if _, ok := listed.GetCustomAttributes()[factoryworkflow.TicketStatusAttribute]; ok {
		return nil
	}
	if _, err := operator.AddSearchAttributes(ctx, &operatorservice.AddSearchAttributesRequest{
		Namespace:        namespace,
		SearchAttributes: map[string]enumspb.IndexedValueType{factoryworkflow.TicketStatusAttribute: enumspb.INDEXED_VALUE_TYPE_KEYWORD},
	}); err != nil {
		return fmt.Errorf("add search attribute %s to namespace %s: %w", factoryworkflow.TicketStatusAttribute, namespace, err)
	}
	return nil
}

func scheduleOptions(taskQueue string) []client.ScheduleOptions {
	return []client.ScheduleOptions{
		newScheduleOptions(EnqueueScheduleID, enqueueEvery, factoryworkflow.EnqueueWorkflowID, factoryworkflow.EnqueueWorkflowName, taskQueue),
		newScheduleOptions(DispatchScheduleID, dispatchEvery, factoryworkflow.DispatchTickWorkflowID, factoryworkflow.DispatchTickWorkflowName, taskQueue),
	}
}

func newScheduleOptions(scheduleID string, every time.Duration, workflowID string, workflowName string, taskQueue string) client.ScheduleOptions {
	return client.ScheduleOptions{
		ID:      scheduleID,
		Spec:    client.ScheduleSpec{Intervals: []client.ScheduleIntervalSpec{{Every: every}}},
		Overlap: enumspb.SCHEDULE_OVERLAP_POLICY_SKIP,
		Action: &client.ScheduleWorkflowAction{
			ID:        workflowID,
			Workflow:  workflowName,
			TaskQueue: taskQueue,
		},
	}
}

func ensureSchedules(ctx context.Context, schedules client.ScheduleClient, taskQueue string) error {
	for _, options := range scheduleOptions(taskQueue) {
		if _, err := schedules.Create(ctx, options); err != nil && !errors.Is(err, temporal.ErrScheduleAlreadyRunning) {
			return fmt.Errorf("create schedule %s: %w", options.ID, err)
		}
	}
	return nil
}
