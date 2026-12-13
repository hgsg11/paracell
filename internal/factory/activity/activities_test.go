package activity

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/factory/domain/port"
	"github.com/hgsg11/paracell/internal/factory/workflow/event"
	sdkactivity "go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
)

type heartbeatWaitingAgent struct {
	heartbeat <-chan struct{}
	result    error
}

func (a heartbeatWaitingAgent) QueueTicket(context.Context, string) (port.QueueReport, error) {
	return port.QueueReport{Result: port.QueueResultQueued}, a.wait()
}

func (a heartbeatWaitingAgent) Implement(context.Context, port.ImplementRequest) error {
	return a.wait()
}

func (a heartbeatWaitingAgent) Resume(context.Context, port.ResumeRequest) error { return a.wait() }

func (a heartbeatWaitingAgent) wait() error {
	select {
	case <-a.heartbeat:
		return a.result
	case <-time.After(10 * time.Second):
		return errors.New("no heartbeat was recorded while the agent ran")
	}
}

func newHeartbeatEnvironment() (*testsuite.TestActivityEnvironment, <-chan struct{}) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	heartbeat := make(chan struct{})
	var once sync.Once
	env.SetOnActivityHeartbeatListener(func(*sdkactivity.Info, converter.EncodedValues) {
		once.Do(func() { close(heartbeat) })
	})
	return env, heartbeat
}

func TestActivities_AC3_agentの実行中はheartbeatを記録する(t *testing.T) {
	cases := []struct {
		name string
		run  func(*Activities) any
		arg  any
	}{
		{"QueueTicket", func(a *Activities) any { return a.QueueTicket }, "7"},
		{"Implement", func(a *Activities) any { return a.Implement }, port.ImplementRequest{Issue: "7"}},
		{"Resume", func(a *Activities) any { return a.Resume }, port.ResumeRequest{Issue: "7"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env, heartbeat := newHeartbeatEnvironment()
			activities := &Activities{Agent: heartbeatWaitingAgent{heartbeat: heartbeat}, HeartbeatInterval: time.Millisecond}
			env.RegisterActivity(activities)

			_, err := env.ExecuteActivity(tc.run(activities), tc.arg)

			if err != nil {
				t.Fatalf("%s = %v, want success after a heartbeat", tc.name, err)
			}
		})
	}
}

func TestActivities_AC2_QueueTicketはagentの報告を返す(t *testing.T) {
	env, heartbeat := newHeartbeatEnvironment()
	activities := &Activities{Agent: heartbeatWaitingAgent{heartbeat: heartbeat}, HeartbeatInterval: time.Millisecond}
	env.RegisterActivity(activities)

	encoded, err := env.ExecuteActivity(activities.QueueTicket, "7")

	if err != nil {
		t.Fatal(err)
	}
	var report port.QueueReport
	if err := encoded.Get(&report); err != nil || report.Result != port.QueueResultQueued {
		t.Fatalf("QueueTicket = %+v, %v; want the queued report", report, err)
	}
}

func TestActivities_AC3_agentのエラーを返す(t *testing.T) {
	env, heartbeat := newHeartbeatEnvironment()
	activities := &Activities{Agent: heartbeatWaitingAgent{heartbeat: heartbeat, result: errors.New("claude exited with status 1")}, HeartbeatInterval: time.Millisecond}
	env.RegisterActivity(activities)

	_, err := env.ExecuteActivity(activities.Implement, port.ImplementRequest{Issue: "7"})

	if err == nil || !strings.Contains(err.Error(), "claude exited with status 1") {
		t.Fatalf("Implement error = %v, want the agent error", err)
	}
}

type recordingAgent struct {
	heartbeatWaitingAgent
	implements []port.ImplementRequest
}

func (a *recordingAgent) Implement(_ context.Context, request port.ImplementRequest) error {
	a.implements = append(a.implements, request)
	return nil
}

func TestActivities_AC1_Implementはactivityの試行回数をagentに渡す(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	agent := &recordingAgent{}
	activities := &Activities{Agent: agent, HeartbeatInterval: time.Hour}
	env.RegisterActivity(activities)

	_, err := env.ExecuteActivity(activities.Implement, port.ImplementRequest{Issue: "7", SessionID: "s-1"})

	if err != nil {
		t.Fatal(err)
	}
	if len(agent.implements) != 1 || agent.implements[0].Attempt != 1 || agent.implements[0].SessionID != "s-1" {
		t.Fatalf("implements = %+v, want one request with attempt 1", agent.implements)
	}
}

type failingEvents struct {
	err       error
	delivered []string
}

func (e *failingEvents) Deliver(_ context.Context, delivery event.Delivery) error {
	e.delivered = append(e.delivered, delivery.WorkflowID)
	return e.err
}

func TestActivities_AC3_Publishは配信に失敗したらそこで止めてエラーを返す(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	events := &failingEvents{err: errors.New("temporal unavailable")}
	activities := &Activities{Events: events}
	env.RegisterActivity(activities)
	deliveries := []event.Delivery{
		{WorkflowID: "ticket-1", Event: event.Event{Name: "ticket.started", Issue: "1"}},
		{WorkflowID: "dispatch", Event: event.Event{Name: "ticket.started", Issue: "1"}},
	}

	_, err := env.ExecuteActivity(activities.Publish, deliveries)

	if err == nil || !strings.Contains(err.Error(), "temporal unavailable") || !strings.Contains(err.Error(), "ticket-1") {
		t.Fatalf("Publish error = %v, want the delivery error for ticket-1", err)
	}
	if len(events.delivered) != 1 {
		t.Fatalf("delivered to %v, want only ticket-1", events.delivered)
	}
}
