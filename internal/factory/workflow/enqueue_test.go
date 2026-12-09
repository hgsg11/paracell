package workflow_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	factoryworkflow "github.com/hgsg11/paracell/internal/factory/workflow"
)

func TestEnqueue_AC3_agentが登録したissueはticket_enqueuedをticketとdispatchへ発行する(t *testing.T) {
	fakes := newFakes()
	fakes.tickets.issues = ticket.Issues{{Number: "10", CreatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}}
	fakes.agent.accepts["10"] = true
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if want := []string{"ticket-10 ticket.enqueued", "dispatch ticket.enqueued"}; !slices.Equal(fakes.events.targets(), want) {
		t.Fatalf("deliveries = %v, want %v", fakes.events.targets(), want)
	}
	if len(fakes.tickets.rejections) != 0 {
		t.Fatalf("rejections = %+v, want none", fakes.tickets.rejections)
	}
}

func TestEnqueue_AC3_agentが登録しなかったissueはコメントと失敗ラベルを依頼し発行しない(t *testing.T) {
	fakes := newFakes()
	fakes.tickets.issues = ticket.Issues{{Number: "11"}}
	fakes.agent.queueErr = errors.New("RESULT: rejected")
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if len(fakes.tickets.rejections) != 1 || fakes.tickets.rejections[0].issue != "11" || !strings.Contains(fakes.tickets.rejections[0].agentError, "RESULT: rejected") {
		t.Fatalf("rejections = %+v, want issue 11 with the agent error", fakes.tickets.rejections)
	}
	if len(fakes.events.targets()) != 0 {
		t.Fatalf("deliveries = %v, want none", fakes.events.targets())
	}
}

func TestEnqueue_AC3_agentが成功しても登録されていなければ拒否として扱う(t *testing.T) {
	fakes := newFakes()
	fakes.tickets.issues = ticket.Issues{{Number: "12"}}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if len(fakes.tickets.rejections) != 1 || fakes.tickets.rejections[0] != (rejection{issue: "12"}) {
		t.Fatalf("rejections = %+v, want issue 12 without an agent error", fakes.tickets.rejections)
	}
}

func TestEnqueue_AC3_登録済みと失敗ラベル付きのissueはagentに渡さない(t *testing.T) {
	fakes := newFakes()
	fakes.tickets.issues = ticket.Issues{{Number: "13"}, {Number: "14", Labels: []string{"factory-failed"}}}
	fakes.engine.tickets = ticket.RegisteredTickets{{Issue: "13"}}
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if len(fakes.agent.queued) != 0 || len(fakes.events.targets()) != 0 || len(fakes.tickets.rejections) != 0 {
		t.Fatalf("queued = %v, deliveries = %v, rejections = %+v; want nothing", fakes.agent.queued, fakes.events.targets(), fakes.tickets.rejections)
	}
}

func TestEnqueue_AC3_古いissueから順にagentへ渡す(t *testing.T) {
	fakes := newFakes()
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	fakes.tickets.issues = ticket.Issues{{Number: "21", CreatedAt: base.Add(time.Hour)}, {Number: "20", CreatedAt: base}}
	fakes.agent.accepts["20"] = true
	fakes.agent.accepts["21"] = true
	env := newEnvironment(t, testSettings(), fakes)

	env.ExecuteWorkflow(factoryworkflow.EnqueueWorkflowName)

	requireCompleted(t, env)
	if want := []string{"20", "21"}; !slices.Equal(fakes.agent.queued, want) {
		t.Fatalf("queued = %v, want %v", fakes.agent.queued, want)
	}
}
