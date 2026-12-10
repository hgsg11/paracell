package workflow_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/factory/activity"
	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"github.com/hgsg11/paracell/internal/factory/port"
	factoryworkflow "github.com/hgsg11/paracell/internal/factory/workflow"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

type fakeEngine struct {
	mu            sync.Mutex
	tickets       ticket.RegisteredTickets
	startResults  map[string]ticket.StartResult
	startErrs     map[string]error
	workdirErr    error
	finishErr     error
	abandonErr    error
	onStart       func(issue string)
	abandonResult []ticket.AbandonResult
	queuedCalls   int
	started       []string
	finished      []string
	abandoned     []string
	dropped       []string
}

func (e *fakeEngine) QueuedTickets(context.Context) (ticket.RegisteredTickets, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.queuedCalls++
	return append(ticket.RegisteredTickets(nil), e.tickets...), nil
}

func (e *fakeEngine) StartTicket(_ context.Context, issue string) (ticket.StartResult, error) {
	e.mu.Lock()
	e.started = append(e.started, issue)
	if err := e.startErrs[issue]; err != nil {
		e.mu.Unlock()
		return "", err
	}
	result, ok := e.startResults[issue]
	if !ok {
		result = ticket.StartResultStarted
	}
	if result == ticket.StartResultStarted {
		for i := range e.tickets {
			if e.tickets[i].Issue == issue {
				e.tickets[i].Started = true
			}
		}
	}
	hook := e.onStart
	e.onStart = nil
	e.mu.Unlock()
	if hook != nil {
		hook(issue)
	}
	return result, nil
}

func (e *fakeEngine) TicketWorkdir(_ context.Context, issue string) (string, error) {
	if e.workdirErr != nil {
		return "", e.workdirErr
	}
	return "/project/.paracell/cells/" + issue, nil
}

func (e *fakeEngine) FinishTicket(_ context.Context, issue string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.finished = append(e.finished, issue)
	return e.finishErr
}

func (e *fakeEngine) AbandonTicket(_ context.Context, issue string) (ticket.AbandonResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.abandoned = append(e.abandoned, issue)
	if e.abandonErr != nil {
		return ticket.AbandonResult{}, e.abandonErr
	}
	if len(e.abandonResult) == 0 {
		return ticket.AbandonResult{}, nil
	}
	result := e.abandonResult[0]
	e.abandonResult = e.abandonResult[1:]
	return result, nil
}

func (e *fakeEngine) DropTicket(_ context.Context, issue string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.dropped = append(e.dropped, issue)
	return nil
}

func (e *fakeEngine) register(issue string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tickets = append(e.tickets, ticket.RegisteredTicket{Issue: issue})
}

type rejection struct {
	issue      string
	agentError string
}

type helpRequest struct {
	issue  string
	reason string
}

type fakeTickets struct {
	mu           sync.Mutex
	issues       ticket.Issues
	lookup       port.PullRequestLookup
	lookupErr    error
	reports      []port.PullRequestReport
	reportErr    error
	helpErr      error
	rejections   []rejection
	helpRequests []helpRequest
	reportCalls  int
}

func (s *fakeTickets) SelectedIssues(context.Context) (ticket.Issues, error) {
	return s.issues, nil
}

func (s *fakeTickets) ReportQueueRejected(_ context.Context, issue string, agentError string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rejections = append(s.rejections, rejection{issue: issue, agentError: agentError})
	return nil
}

func (s *fakeTickets) RequestHumanHelp(_ context.Context, issue string, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.helpRequests = append(s.helpRequests, helpRequest{issue: issue, reason: reason})
	return s.helpErr
}

func (s *fakeTickets) FindPullRequest(context.Context, string) (port.PullRequestLookup, error) {
	return s.lookup, s.lookupErr
}

func (s *fakeTickets) PullRequestReport(context.Context, int) (port.PullRequestReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reportCalls++
	if s.reportErr != nil {
		return port.PullRequestReport{}, s.reportErr
	}
	report := s.reports[0]
	if len(s.reports) > 1 {
		s.reports = s.reports[1:]
	}
	return report, nil
}

type fakeAgent struct {
	mu          sync.Mutex
	engine      *fakeEngine
	accepts     map[string]bool
	queueErr    error
	failures    int
	onImplement func(ctx context.Context) error
	queued      []string
	implements  []port.ImplementRequest
	resumes     []port.ResumeRequest
}

func (a *fakeAgent) QueueTicket(_ context.Context, issue string) error {
	a.mu.Lock()
	a.queued = append(a.queued, issue)
	a.mu.Unlock()
	if a.accepts[issue] {
		a.engine.register(issue)
		return nil
	}
	return a.queueErr
}

func (a *fakeAgent) Implement(ctx context.Context, request port.ImplementRequest) error {
	a.mu.Lock()
	a.implements = append(a.implements, request)
	hook := a.onImplement
	a.onImplement = nil
	a.mu.Unlock()
	if hook != nil {
		return hook(ctx)
	}
	return a.nextResult()
}

func (a *fakeAgent) Resume(_ context.Context, request port.ResumeRequest) error {
	a.mu.Lock()
	a.resumes = append(a.resumes, request)
	a.mu.Unlock()
	return a.nextResult()
}

func (a *fakeAgent) nextResult() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.failures > 0 {
		a.failures--
		return errors.New("claude exited with status 1")
	}
	return nil
}

type fakeEvents struct {
	mu         sync.Mutex
	deliveries []port.Delivery
}

func (e *fakeEvents) Deliver(_ context.Context, delivery port.Delivery) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.deliveries = append(e.deliveries, delivery)
	return nil
}

func (e *fakeEvents) targets() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var targets []string
	for _, delivery := range e.deliveries {
		targets = append(targets, delivery.WorkflowID+" "+delivery.Signal)
	}
	return targets
}

func (e *fakeEvents) workflowTypes() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var types []string
	for _, delivery := range e.deliveries {
		types = append(types, delivery.WorkflowType)
	}
	return types
}

type factoryFakes struct {
	engine  *fakeEngine
	tickets *fakeTickets
	agent   *fakeAgent
	events  *fakeEvents
}

func newFakes() factoryFakes {
	engine := &fakeEngine{startResults: map[string]ticket.StartResult{}, startErrs: map[string]error{}}
	return factoryFakes{
		engine:  engine,
		tickets: &fakeTickets{},
		agent:   &fakeAgent{engine: engine, accepts: map[string]bool{}},
		events:  &fakeEvents{},
	}
}

func testSettings() factoryworkflow.Settings {
	return factoryworkflow.Settings{FailedLabel: "factory-failed", MaxImplementing: 3, Model: "opus", ReviewPollInterval: 3 * time.Minute}
}

func newEnvironment(t *testing.T, settings factoryworkflow.Settings, fakes factoryFakes) *testsuite.TestWorkflowEnvironment {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	flows := factoryworkflow.Workflows{Settings: settings}
	env.RegisterWorkflowWithOptions(flows.Enqueue, workflow.RegisterOptions{Name: factoryworkflow.EnqueueWorkflowName})
	env.RegisterWorkflowWithOptions(flows.Dispatch, workflow.RegisterOptions{Name: factoryworkflow.DispatchWorkflowName})
	env.RegisterWorkflowWithOptions(flows.DispatchTick, workflow.RegisterOptions{Name: factoryworkflow.DispatchTickWorkflowName})
	env.RegisterWorkflowWithOptions(flows.Ticket, workflow.RegisterOptions{Name: factoryworkflow.TicketWorkflowName})
	env.RegisterActivity(&activity.Activities{
		Engine:            fakes.engine,
		Tickets:           fakes.tickets,
		Agent:             fakes.agent,
		Events:            fakes.events,
		HeartbeatInterval: 10 * time.Millisecond,
	})
	return env
}

func requireCompleted(t *testing.T, env *testsuite.TestWorkflowEnvironment) {
	t.Helper()
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		t.Fatalf("workflow failed: %v", err)
	}
}
