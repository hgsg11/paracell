package temporal

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/factory/workflow/event"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

type recordingStarter struct {
	err          error
	signalErr    error
	signaled     []string
	workflowID   string
	signal       string
	signalArg    any
	options      client.StartWorkflowOptions
	workflow     any
	workflowArgs []any
}

func (s *recordingStarter) SignalWithStartWorkflow(_ context.Context, workflowID string, signalName string, signalArg any,
	options client.StartWorkflowOptions, workflow any, workflowArgs ...any) (client.WorkflowRun, error) {
	s.workflowID, s.signal, s.signalArg, s.options, s.workflow, s.workflowArgs = workflowID, signalName, signalArg, options, workflow, workflowArgs
	return nil, s.err
}

func (s *recordingStarter) SignalWorkflow(_ context.Context, workflowID string, _ string, signalName string, _ any) error {
	s.signaled = append(s.signaled, workflowID+" "+signalName)
	return s.signalErr
}

func TestDeliver_AC3_signal_with_startで宛先のworkflowを起動する(t *testing.T) {
	starter := &recordingStarter{}
	adapter := EventAdapter{Client: starter, TaskQueue: "paracell-factory"}

	err := adapter.Deliver(context.Background(), event.Delivery{
		WorkflowID: "ticket-5", WorkflowType: "ticket", Signal: "ticket.started", Event: event.Event{Name: "ticket.started", Issue: "5"},
	})

	if err != nil {
		t.Fatal(err)
	}
	if starter.workflowID != "ticket-5" || starter.signal != "ticket.started" || starter.options.ID != "ticket-5" || starter.options.TaskQueue != "paracell-factory" || starter.workflow != "ticket" {
		t.Fatalf("signal-with-start = %+v", starter)
	}
	event := event.Event{Name: "ticket.started", Issue: "5"}
	if starter.signalArg != event || len(starter.workflowArgs) != 1 || starter.workflowArgs[0] != event {
		t.Fatalf("signal argument = %+v, workflow arguments = %+v; want the event in both", starter.signalArg, starter.workflowArgs)
	}
}

func TestDeliver_AC3_signal_with_startの失敗を宛先付きで返す(t *testing.T) {
	failure := errors.New("namespace not found")
	adapter := EventAdapter{Client: &recordingStarter{err: failure}, TaskQueue: "paracell-factory"}

	err := adapter.Deliver(context.Background(), event.Delivery{WorkflowID: "dispatch", WorkflowType: "dispatch", Signal: "ticket.finished"})

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "dispatch") {
		t.Fatalf("error = %v, want the wrapped failure", err)
	}
}

func TestDeliver_AC3_workflowの型がなければ動いているworkflowにsignalだけを送り起動しない(t *testing.T) {
	starter := &recordingStarter{}
	adapter := EventAdapter{Client: starter, TaskQueue: "paracell-factory"}

	err := adapter.Deliver(context.Background(), event.Delivery{
		WorkflowID: "ticket-5", Signal: "ticket.started", Event: event.Event{Name: "ticket.started", Issue: "5"},
	})

	if err != nil {
		t.Fatal(err)
	}
	if len(starter.signaled) != 1 || starter.signaled[0] != "ticket-5 ticket.started" || starter.workflowID != "" {
		t.Fatalf("signaled = %v, started = %q; want only a signal to ticket-5", starter.signaled, starter.workflowID)
	}
}

func TestDeliver_AC3_signalだけの宛先が動いていなければ配信済みとして扱う(t *testing.T) {
	adapter := EventAdapter{Client: &recordingStarter{signalErr: serviceerror.NewNotFound("workflow not found")}, TaskQueue: "paracell-factory"}

	err := adapter.Deliver(context.Background(), event.Delivery{WorkflowID: "ticket-5", Signal: "ticket.started"})

	if err != nil {
		t.Fatalf("error = %v, want nil for a closed workflow", err)
	}
}

func TestDeliver_AC3_signalだけの配信のほかの失敗は宛先付きで返す(t *testing.T) {
	failure := errors.New("namespace not found")
	adapter := EventAdapter{Client: &recordingStarter{signalErr: failure}, TaskQueue: "paracell-factory"}

	err := adapter.Deliver(context.Background(), event.Delivery{WorkflowID: "ticket-5", Signal: "ticket.started"})

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "ticket-5") {
		t.Fatalf("error = %v, want the wrapped failure", err)
	}
}
