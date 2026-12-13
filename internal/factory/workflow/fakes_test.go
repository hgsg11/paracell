package workflow_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/factory/activity"
	"github.com/hgsg11/paracell/internal/factory/domain/port"
	factoryworkflow "github.com/hgsg11/paracell/internal/factory/workflow"
	"github.com/hgsg11/paracell/internal/factory/workflow/event"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

type registeredTicket struct {
	issue   string
	started bool
}

type fakeParacell struct {
	mu            sync.Mutex
	tickets       []registeredTicket
	startResults  map[string]port.StartResult
	startErrs     map[string]error
	workdirErr    error
	finishErr     error
	abandonErr    error
	dropErr       error
	onStart       func(issue string)
	abandonResult []port.AbandonResult
	queuedCalls   int
	started       []string
	finished      []string
	abandoned     []string
	dropped       []string
}

func (p *fakeParacell) QueuedTickets(context.Context) (port.QueuedTickets, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.queuedCalls++
	var queued port.QueuedTickets
	for _, ticket := range p.tickets {
		if ticket.started {
			queued.Started = append(queued.Started, ticket.issue)
		} else {
			queued.Waiting = append(queued.Waiting, ticket.issue)
		}
	}
	return queued, nil
}

func (p *fakeParacell) StartTicket(_ context.Context, issue string) (port.StartResult, error) {
	p.mu.Lock()
	p.started = append(p.started, issue)
	if err := p.startErrs[issue]; err != nil {
		p.mu.Unlock()
		return "", err
	}
	result, ok := p.startResults[issue]
	if !ok {
		result = port.StartResultStarted
	}
	if result == port.StartResultStarted {
		for i := range p.tickets {
			if p.tickets[i].issue == issue {
				p.tickets[i].started = true
			}
		}
	}
	hook := p.onStart
	p.onStart = nil
	p.mu.Unlock()
	if hook != nil {
		hook(issue)
	}
	return result, nil
}

func (p *fakeParacell) TicketWorkdir(_ context.Context, issue string) (string, error) {
	if p.workdirErr != nil {
		return "", p.workdirErr
	}
	return "/project/.paracell/cells/" + issue, nil
}

func (p *fakeParacell) FinishTicket(_ context.Context, issue string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.finished = append(p.finished, issue)
	return p.finishErr
}

func (p *fakeParacell) AbandonTicket(_ context.Context, issue string) (port.AbandonResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.abandoned = append(p.abandoned, issue)
	if p.abandonErr != nil {
		return port.AbandonResult{}, p.abandonErr
	}
	if len(p.abandonResult) == 0 {
		return port.AbandonResult{}, nil
	}
	result := p.abandonResult[0]
	p.abandonResult = p.abandonResult[1:]
	return result, nil
}

func (p *fakeParacell) DropTicket(_ context.Context, issue string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.dropped = append(p.dropped, issue)
	return p.dropErr
}

func (p *fakeParacell) register(issue string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tickets = append(p.tickets, registeredTicket{issue: issue})
}

func (p *fakeParacell) abandonCalls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.abandoned)
}

type failureReport struct {
	issue   string
	message string
}

type mark struct {
	issue  string
	status string
}

type fakeTracker struct {
	mu                sync.Mutex
	ready             []string
	withdrawn         []string
	notPlannedTickets []string
	notPlannedCards   []string
	failed            map[string]bool
	queryArgs         map[string][]string
	marks             []mark
	markErrs          map[mark]error
	failures          []failureReport
	reportErr         error
	hasFailureErr     error
	hasFailureCalls   int
}

func (t *fakeTracker) ReadyTickets(_ context.Context, registered []string) ([]string, error) {
	return t.answer("ReadyTickets", registered, t.ready), nil
}

func (t *fakeTracker) WithdrawnTickets(_ context.Context, waiting []string) ([]string, error) {
	return t.answer("WithdrawnTickets", waiting, t.withdrawn), nil
}

func (t *fakeTracker) NotPlannedTickets(_ context.Context, registered []string) ([]string, error) {
	return t.answer("NotPlannedTickets", registered, t.notPlannedTickets), nil
}

func (t *fakeTracker) NotPlannedCards(_ context.Context, registered []string) ([]string, error) {
	return t.answer("NotPlannedCards", registered, t.notPlannedCards), nil
}

func (t *fakeTracker) answer(query string, issues []string, configured []string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.queryArgs[query] = slices.Clone(issues)
	return slices.Clone(configured)
}

func (t *fakeTracker) argsOf(query string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.queryArgs[query])
}

func (t *fakeTracker) HasFailure(_ context.Context, issue string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.hasFailureCalls++
	if t.hasFailureErr != nil {
		return false, t.hasFailureErr
	}
	return t.failed[issue], nil
}

func (t *fakeTracker) MarkQueued(_ context.Context, issue string) error {
	return t.record(issue, "Queued")
}

func (t *fakeTracker) MarkImplementing(_ context.Context, issue string) error {
	return t.record(issue, "Implementing")
}

func (t *fakeTracker) MarkInReview(_ context.Context, issue string) error {
	return t.record(issue, "InReview")
}

func (t *fakeTracker) MarkDone(_ context.Context, issue string) error {
	return t.record(issue, "Done")
}

func (t *fakeTracker) MarkNotPlanned(_ context.Context, issue string) error {
	return t.record(issue, "NotPlanned")
}

func (t *fakeTracker) record(issue string, status string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.markErrs[mark{issue: issue, status: status}]; err != nil {
		return err
	}
	t.marks = append(t.marks, mark{issue: issue, status: status})
	return nil
}

func (t *fakeTracker) ReportFailure(_ context.Context, issue string, message string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.reportErr != nil {
		return t.reportErr
	}
	t.failed[issue] = true
	t.failures = append(t.failures, failureReport{issue: issue, message: message})
	return nil
}

func (t *fakeTracker) clearFailure(issue string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.failed, issue)
}

func (t *fakeTracker) reported() []failureReport {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.failures)
}

func (t *fakeTracker) statuses(issue string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var statuses []string
	for _, recorded := range t.marks {
		if recorded.issue == issue {
			statuses = append(statuses, recorded.status)
		}
	}
	return statuses
}

type fakeCodeReview struct {
	mu         sync.Mutex
	lookup     port.PullRequestLookup
	lookupErr  error
	states     []port.PullRequestState
	stateErr   error
	stateCalls int
}

func (c *fakeCodeReview) FindPullRequest(context.Context, string) (port.PullRequestLookup, error) {
	return c.lookup, c.lookupErr
}

func (c *fakeCodeReview) PullRequestState(context.Context, int) (port.PullRequestState, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stateCalls++
	if c.stateErr != nil {
		return "", c.stateErr
	}
	state := c.states[0]
	if len(c.states) > 1 {
		c.states = c.states[1:]
	}
	return state, nil
}

func (c *fakeCodeReview) setStates(states ...port.PullRequestState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.states = states
}

type fakeAgent struct {
	mu          sync.Mutex
	paracell    *fakeParacell
	accepts     map[string]bool
	queueReport port.QueueReport
	queueErr    error
	failures    int
	onImplement func(ctx context.Context) error
	queued      []string
	implements  []port.ImplementRequest
	resumes     []port.ResumeRequest
}

func (a *fakeAgent) QueueTicket(_ context.Context, issue string) (port.QueueReport, error) {
	a.mu.Lock()
	a.queued = append(a.queued, issue)
	a.mu.Unlock()
	if a.accepts[issue] {
		a.paracell.register(issue)
		return port.QueueReport{Result: port.QueueResultQueued}, nil
	}
	return a.queueReport, a.queueErr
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
	mu          sync.Mutex
	deliveries  []event.Delivery
	deliverErrs map[string]error
}

func (e *fakeEvents) Deliver(_ context.Context, delivery event.Delivery) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.deliverErrs[delivery.WorkflowID]; err != nil {
		return err
	}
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
	paracell   *fakeParacell
	tracker    *fakeTracker
	codeReview *fakeCodeReview
	agent      *fakeAgent
	events     *fakeEvents
}

func newFakes() factoryFakes {
	paracell := &fakeParacell{startResults: map[string]port.StartResult{}, startErrs: map[string]error{}}
	return factoryFakes{
		paracell:   paracell,
		tracker:    &fakeTracker{failed: map[string]bool{}, queryArgs: map[string][]string{}, markErrs: map[mark]error{}},
		codeReview: &fakeCodeReview{},
		agent:      &fakeAgent{paracell: paracell, accepts: map[string]bool{}},
		events:     &fakeEvents{deliverErrs: map[string]error{}},
	}
}

func testSettings() factoryworkflow.Settings {
	return factoryworkflow.Settings{MaxImplementing: 3, Model: "opus", ReviewPollInterval: 3 * time.Minute, FailurePollInterval: 5 * time.Minute}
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
		Paracell:          fakes.paracell,
		TicketTracker:     fakes.tracker,
		CodeReview:        fakes.codeReview,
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
