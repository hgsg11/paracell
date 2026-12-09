package activity

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/factory/port"
	sdkactivity "go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
)

type heartbeatWaitingAgent struct {
	heartbeat <-chan struct{}
	result    error
}

func (a heartbeatWaitingAgent) QueueTicket(context.Context, string) error { return a.wait() }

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

func TestActivities_AC3_agentのエラーを返す(t *testing.T) {
	env, heartbeat := newHeartbeatEnvironment()
	activities := &Activities{Agent: heartbeatWaitingAgent{heartbeat: heartbeat, result: errors.New("claude exited with status 1")}, HeartbeatInterval: time.Millisecond}
	env.RegisterActivity(activities)

	_, err := env.ExecuteActivity(activities.Implement, port.ImplementRequest{Issue: "7"})

	if err == nil || !strings.Contains(err.Error(), "claude exited with status 1") {
		t.Fatalf("Implement error = %v, want the agent error", err)
	}
}

type failingEvents struct {
	err       error
	delivered []string
}

func (e *failingEvents) Deliver(_ context.Context, delivery port.Delivery) error {
	e.delivered = append(e.delivered, delivery.WorkflowID)
	return e.err
}

func TestActivities_AC3_Publishは配信に失敗したらそこで止めてエラーを返す(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	events := &failingEvents{err: errors.New("temporal unavailable")}
	activities := &Activities{Events: events}
	env.RegisterActivity(activities)
	deliveries := []port.Delivery{
		{WorkflowID: "ticket-1", Event: port.Event{Name: "ticket.started", Issue: "1"}},
		{WorkflowID: "dispatch", Event: port.Event{Name: "ticket.started", Issue: "1"}},
	}

	_, err := env.ExecuteActivity(activities.Publish, deliveries)

	if err == nil || !strings.Contains(err.Error(), "temporal unavailable") || !strings.Contains(err.Error(), "ticket-1") {
		t.Fatalf("Publish error = %v, want the delivery error for ticket-1", err)
	}
	if len(events.delivered) != 1 {
		t.Fatalf("delivered to %v, want only ticket-1", events.delivered)
	}
}
