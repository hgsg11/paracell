package usecase

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/plan"
	"github.com/hgsg11/paracell/internal/engine/domain/template"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

type declaredPaths struct {
	modify []string
	create []string
}

type fakeFiles struct {
	existing map[string]bool
	declared map[string]declaredPaths
}

func (f fakeFiles) ExistingPaths(_ context.Context, paths []plan.WorkspacePath) (plan.ExistingPaths, error) {
	var existing []plan.WorkspacePath
	for _, path := range paths {
		if f.existing[path.Value] {
			existing = append(existing, path)
		}
	}
	return plan.NewExistingPaths(existing), nil
}

func (f fakeFiles) DeclaredPaths(_ context.Context, issue string) ([]string, []string, error) {
	declared := f.declared[issue]
	return declared.modify, declared.create, nil
}

type queueInput struct {
	Issue    string
	Title    string
	Template string
	Prefix   string
	Command  string
	Modify   []string
	Create   []string
}

type queueTestPorts struct {
	*fakePorts
	ids   *sequenceIDGenerator
	files fakeFiles
}

func newQueueTestPorts(files ...string) queueTestPorts {
	ports := queueTestPorts{fakePorts: newFakePorts(), ids: &sequenceIDGenerator{}, files: fakeFiles{existing: map[string]bool{}, declared: map[string]declaredPaths{}}}
	for _, file := range files {
		ports.files.existing[file] = true
	}
	return ports
}

func (p queueTestPorts) fork() ForkCellUseCase {
	fork := newForkCellUseCase(p.fakePorts)
	fork.IDs = p.ids
	return fork
}

func (p queueTestPorts) clean() CleanCellUseCase {
	return newCleanCellUseCase(p.fakePorts)
}

func (p queueTestPorts) declare(input queueInput) EnqueueCellInput {
	p.writePlan(input.Issue, input.Modify, input.Create)
	title := input.Title
	if title == "" {
		title = "title of " + input.Issue
	}
	return EnqueueCellInput{Issue: input.Issue, Title: title, Template: input.Template, Prefix: input.Prefix, Command: input.Command}
}

func (p queueTestPorts) writePlan(issue string, modify []string, create []string) {
	p.files.declared[issue] = declaredPaths{modify: modify, create: create}
}

func (p queueTestPorts) enqueue(t *testing.T, input queueInput) EnqueueCellOutput {
	t.Helper()
	output, err := p.enqueueUseCase().Execute(context.Background(), p.declare(input))
	if err != nil {
		t.Fatal(err)
	}
	return output
}

func (p queueTestPorts) enqueueUseCase() EnqueueCellUseCase {
	return EnqueueCellUseCase{Config: p, Cells: p, Files: p.files, IDs: p.ids}
}

func (p queueTestPorts) startUseCase() StartTicketUseCase {
	return StartTicketUseCase{Cells: p, Fork: p.fork()}
}

func (p queueTestPorts) startTicket(issue string) (StartTicketOutput, error) {
	return p.startUseCase().Execute(context.Background(), StartTicketInput{Issue: issue})
}

func (p queueTestPorts) start(t *testing.T, issues ...string) {
	t.Helper()
	for _, issue := range issues {
		p.startWithInput(t, StartTicketInput{Issue: issue})
	}
}

func (p queueTestPorts) startWithInput(t *testing.T, input StartTicketInput) {
	t.Helper()
	output, err := p.startUseCase().Execute(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if !output.Started {
		t.Fatalf("issue %s was already started", input.Issue)
	}
}

func (p queueTestPorts) startedIssues() []string {
	var issues []string
	for _, group := range p.cells.Groups {
		issues = append(issues, group.Issue())
	}
	return issues
}

func (p queueTestPorts) groupForIssue(issue string) (cell.CellGroup, bool) {
	for _, group := range p.cells.Groups {
		if group.Issue() == issue {
			return group, true
		}
	}
	return cell.CellGroup{}, false
}

func (p queueTestPorts) plannedIssues() []string {
	var issues []string
	for _, item := range p.cells.Plans.Items {
		found, _ := ticket.FindTicket(p.cells.Tickets, item.TicketID)
		issues = append(issues, found.Issue)
	}
	return issues
}

func (p queueTestPorts) queuedIssues() []string {
	var issues []string
	for _, entry := range p.cells.QueueEntries {
		found, _ := ticket.FindTicket(p.cells.Tickets, entry.TicketID)
		issues = append(issues, found.Issue)
	}
	return issues
}

func TestEnqueueCell_AC5_チケットとPlanとQueueEntryを一度に登録しCellは作らない(t *testing.T) {
	ports := newQueueTestPorts("a.go")

	output := ports.enqueue(t, queueInput{Issue: "1", Title: "  開発チケット\tを導入 ", Template: "feat", Modify: []string{"a.go"}, Create: []string{"b.go"}})

	if output.Ticket.ID == "" || len(output.BlockedBy) != 0 {
		t.Fatalf("output = %#v", output)
	}
	stored := ports.ticketOf(t, "1")
	if stored.Title != "開発チケット を導入" || stored.Version != 1 {
		t.Fatalf("ticket = %#v", stored)
	}
	item, ok := ports.cells.Plans.Plan(stored.ID)
	if !ok || item.Sequence != 1 || len(item.Modify) != 1 || item.Modify[0].Value != "a.go" || len(item.Create) != 1 || item.Create[0].Value != "b.go" {
		t.Fatalf("plans = %#v", ports.cells.Plans)
	}
	if len(ports.cells.QueueEntries) != 1 || ports.cells.QueueEntries[0].TicketID != stored.ID || ports.cells.QueueEntries[0].Request.Template != "feat" {
		t.Fatalf("queue entries = %#v", ports.cells.QueueEntries)
	}
	if len(ports.cells.Groups) != 0 || ports.saves != 1 {
		t.Fatalf("groups = %#v, saves = %d", ports.cells.Groups, ports.saves)
	}
}

func TestEnqueueCell_AC5_どれかが弾かれたら何も残さない(t *testing.T) {
	cases := map[string]queueInput{
		"absolute":         {Issue: "1", Template: "feat", Modify: []string{"/a.go"}},
		"outside":          {Issue: "1", Template: "feat", Modify: []string{"../a.go"}},
		"directory":        {Issue: "1", Template: "feat", Create: []string{"dir/"}},
		"glob":             {Issue: "1", Template: "feat", Create: []string{"*.go"}},
		"no paths":         {Issue: "1", Template: "feat"},
		"both kinds":       {Issue: "1", Template: "feat", Modify: []string{"a.go"}, Create: []string{"a.go"}},
		"unknown template": {Issue: "1", Template: "missing", Modify: []string{"a.go"}},
		"unknown prefix":   {Issue: "1", Template: "feat", Prefix: "missing", Modify: []string{"a.go"}},
		"modify missing":   {Issue: "1", Template: "feat", Modify: []string{"missing.go"}},
		"create existing":  {Issue: "1", Template: "feat", Create: []string{"a.go"}},
		"blank title":      {Issue: "1", Title: " \t ", Template: "feat", Modify: []string{"a.go"}},
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			ports := newQueueTestPorts("a.go")

			_, err := ports.enqueueUseCase().Execute(context.Background(), ports.declare(input))

			if err == nil {
				t.Fatal("invalid input accepted")
			}
			if len(ports.cells.Tickets) != 0 || len(ports.cells.Plans.Items) != 0 || len(ports.cells.QueueEntries) != 0 || len(ports.cells.Groups) != 0 {
				t.Fatalf("state changed: %#v", ports.cells)
			}
		})
	}
}

func TestEnqueueCell_AC5_Plansに弾かれたら先に登録したチケットも残さない(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Create: []string{"new.go"}})

	_, err := ports.enqueueUseCase().Execute(context.Background(), ports.declare(queueInput{Issue: "2", Template: "feat", Create: []string{"new.go"}}))

	if err == nil || !strings.Contains(err.Error(), `create "new.go"`) {
		t.Fatalf("error = %v", err)
	}
	if got := ports.plannedIssues(); !reflect.DeepEqual(got, []string{"1"}) || len(ports.cells.Tickets) != 1 || len(ports.cells.QueueEntries) != 1 {
		t.Fatalf("state changed: %#v", ports.cells)
	}
}

func TestEnqueueCellは重なる先行チケットがあれば待つ相手を返す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})

	output := ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"a.go"}})
	disjoint := ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Create: []string{"c.go"}})

	if !reflect.DeepEqual(output.BlockedBy, []string{"1"}) || len(disjoint.BlockedBy) != 0 {
		t.Fatalf("output = %#v, disjoint = %#v", output, disjoint)
	}
}

func TestEnqueueCellは同じissueのチケットやCellがあれば拒否する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-x", "9", "feat"})
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	before := copyCellSet(ports.cells)

	_, ticketErr := ports.enqueueUseCase().Execute(context.Background(), ports.declare(queueInput{Issue: "9", Template: "feat", Modify: []string{"a.go"}}))
	_, waitingErr := ports.enqueueUseCase().Execute(context.Background(), ports.declare(queueInput{Issue: "1", Template: "feat", Create: []string{"z.go"}}))

	if ticketErr == nil || !strings.Contains(ticketErr.Error(), "already has a ticket") {
		t.Fatalf("started ticket: error = %v", ticketErr)
	}
	if waitingErr == nil || !strings.Contains(waitingErr.Error(), "already has a ticket") {
		t.Fatalf("waiting ticket: error = %v", waitingErr)
	}
	if !reflect.DeepEqual(ports.cells, before) {
		t.Fatalf("rejected enqueue changed the state: %#v", ports.cells)
	}
}

func TestEnqueueCellは同じCell名になる別のissueのチケットがあれば拒否する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "feature 109", Template: "feat", Modify: []string{"a.go"}})
	before := copyCellSet(ports.cells)

	_, err := ports.enqueueUseCase().Execute(context.Background(), ports.declare(queueInput{Issue: "feature-109", Template: "feat", Create: []string{"z.go"}}))

	if err == nil || !strings.Contains(err.Error(), `cell name "feature-109"`) {
		t.Fatalf("error = %v, want the cell name error", err)
	}
	if !reflect.DeepEqual(ports.cells, before) {
		t.Fatalf("rejected enqueue changed the state: %#v", ports.cells)
	}
}

func TestEnqueueCellはdequeueしたissueをもう一度登録できる(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	first := ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	if err := (DequeueCellUseCase{Cells: ports}).Execute(context.Background(), DequeueCellInput{Issue: "1"}); err != nil {
		t.Fatal(err)
	}

	output := ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})

	if len(ports.cells.Tickets) != 1 || ports.cells.Tickets[0].ID != output.Ticket.ID || output.Ticket.ID == first.Ticket.ID {
		t.Fatalf("tickets = %#v", ports.cells.Tickets)
	}
}

func TestStartTicket_AC5a_指定したチケットのQueueEntryからCellを作りentryはチケットを消すまで残す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Create: []string{"c.go"}})
	first := ports.ticketOf(t, "1")

	ports.start(t, "1", "3")

	group, ok := ports.groupForIssue("1")
	if !ok || group.TicketID() != first.ID || group.Template() != "feat" || group.Creation().Status() != cell.CreationReady {
		t.Fatalf("group = %#v", group)
	}
	if got := ports.startedIssues(); !reflect.DeepEqual(got, []string{"1", "3"}) || len(ports.cells.Tickets) != 3 {
		t.Fatalf("cells = %v, tickets = %#v", got, ports.cells.Tickets)
	}
	if got := ports.queuedIssues(); !reflect.DeepEqual(got, []string{"1", "2", "3"}) {
		t.Fatalf("queue entries = %v", got)
	}
	if got := ports.plannedIssues(); !reflect.DeepEqual(got, []string{"1", "2", "3"}) {
		t.Fatalf("plans = %v", got)
	}
}

func TestStartTicket_AC2_AC5a_開始済みのチケットに2回目のstartをしても何もせず成功する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.start(t, "1")
	ports.calls = nil
	before := copyCellSet(ports.cells)

	output, err := ports.startTicket("1")

	if err != nil || output.Started {
		t.Fatalf("output = %#v, err = %v", output, err)
	}
	if !reflect.DeepEqual(ports.cells, before) || len(ports.calls) != 0 {
		t.Fatalf("state = %#v, calls = %q", ports.cells, ports.calls)
	}
}

func TestStartTicket_AC5a_待っているチケットは待ち先のissueを示して拒否し何も変えない(t *testing.T) {
	ports := newQueueTestPorts("a.go", "b.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"b.go"}})
	ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Modify: []string{"a.go", "b.go"}})
	ports.start(t, "1")
	ports.calls = nil
	before := copyCellSet(ports.cells)

	_, err := ports.startTicket("3")

	if err == nil || !strings.Contains(err.Error(), "waits for issues 1, 2") {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(ports.cells, before) || len(ports.calls) != 0 {
		t.Fatalf("state = %#v, calls = %q", ports.cells, ports.calls)
	}
}

func TestStartTicketは存在しないチケットと空のissueを拒否する(t *testing.T) {
	ports := newQueueTestPorts()

	_, missingErr := ports.startTicket("9")
	_, emptyErr := ports.startTicket("")

	if !errors.Is(missingErr, domain.ErrNotFound) {
		t.Fatalf("missing: error = %v", missingErr)
	}
	if emptyErr == nil || !strings.Contains(emptyErr.Error(), "issue is required") {
		t.Fatalf("empty: error = %v", emptyErr)
	}
	if len(ports.calls) != 0 || len(ports.cells.Groups) != 0 {
		t.Fatalf("calls = %q, groups = %#v", ports.calls, ports.cells.Groups)
	}
}

func TestDoneTicket_AC2_CellとチケットとPlanを消し待っていたチケットをStartで開始できるようにする(t *testing.T) {
	ports := newQueueTestPorts("a.go", "b.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go", "b.go"}})
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"b.go"}})
	ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "4", Template: "feat", Modify: []string{"a.go"}})
	ports.start(t, "1")
	if _, err := ports.startTicket("2"); err == nil {
		t.Fatal("issue 2 started before issue 1 was done")
	}

	err := (DoneTicketUseCase{Cells: ports, Clean: ports.clean()}).Execute(context.Background(), DoneTicketInput{Issue: "1"})

	if err != nil {
		t.Fatal(err)
	}
	ports.start(t, "2", "3")
	if _, found := ticket.FindIssueTicket(ports.cells.Tickets, "1"); found {
		t.Fatalf("tickets = %#v", ports.cells.Tickets)
	}
	if indexOf(ports.calls, "workspace:clean", false) < 0 || indexOf(ports.calls, "source:clean", false) < 0 || indexOf(ports.calls, "celldir:remove", false) < 0 {
		t.Fatalf("done did not clean the cell resources: %q", ports.calls)
	}
	if got := ports.startedIssues(); !reflect.DeepEqual(got, []string{"2", "3"}) {
		t.Fatalf("cells = %#v", got)
	}
	if _, err := ports.startTicket("4"); err == nil || !strings.Contains(err.Error(), "waits for issues 3") {
		t.Fatalf("issue 4: error = %v", err)
	}
	if got := ports.plannedIssues(); !reflect.DeepEqual(got, []string{"2", "3", "4"}) {
		t.Fatalf("plans = %v", got)
	}
}

func TestDoneTicket_AC2_コンテナのあるCellのコンテナも消す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.config = newContainerTemplatePorts(t, "app").config
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.start(t, "1")
	ports.calls = nil

	err := (DoneTicketUseCase{Cells: ports, Clean: ports.clean()}).Execute(context.Background(), DoneTicketInput{Issue: "1"})

	if err != nil {
		t.Fatal(err)
	}
	if indexOf(ports.calls, "containers:clean", false) < 0 || len(ports.cleanedContainers.Items()) != 1 {
		t.Fatalf("calls = %q, cleaned containers = %#v", ports.calls, ports.cleanedContainers)
	}
	if len(ports.cells.Groups)+len(ports.cells.Tickets)+len(ports.cells.Plans.Items) != 0 {
		t.Fatalf("done left state: %#v", ports.cells)
	}
}

func TestStartTicket_AC5a_Cellを片付けた開始済みのチケットをもう一度開始する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.start(t, "1")
	group, _ := ports.groupForIssue("1")
	if err := ports.clean().Execute(context.Background(), CleanCellInput{Cell: group.ID()}); err != nil {
		t.Fatal(err)
	}

	output, err := ports.startTicket("1")

	if err != nil || !output.Started {
		t.Fatalf("output = %#v, err = %v", output, err)
	}
	if got := ports.startedIssues(); !reflect.DeepEqual(got, []string{"1"}) {
		t.Fatalf("cells = %v", got)
	}
}

func TestDoneAbandonDequeueは空のissueを拒否し何も変えない(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.calls = nil
	before := copyCellSet(ports.cells)

	errs := map[string]error{
		"done":    (DoneTicketUseCase{Cells: ports, Clean: ports.clean()}).Execute(context.Background(), DoneTicketInput{Issue: ""}),
		"abandon": (AbandonTicketUseCase{Cells: ports}).Execute(context.Background(), AbandonTicketInput{Issue: ""}),
		"dequeue": (DequeueCellUseCase{Cells: ports}).Execute(context.Background(), DequeueCellInput{Issue: ""}),
	}

	for name, err := range errs {
		if err == nil || !strings.Contains(err.Error(), "issue is required") {
			t.Fatalf("%s: error = %v", name, err)
		}
	}
	if !reflect.DeepEqual(ports.cells, before) || len(ports.calls) != 0 {
		t.Fatalf("state = %#v, calls = %q", ports.cells, ports.calls)
	}
}

func TestAbandonTicket_AC1_チケットとPlanを消しCellを残して待っていたチケットをStartで開始できるようにする(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"a.go"}})
	ports.start(t, "1")

	err := (AbandonTicketUseCase{Cells: ports}).Execute(context.Background(), AbandonTicketInput{Issue: "1"})

	if err != nil {
		t.Fatal(err)
	}
	ports.start(t, "2")
	if _, found := ticket.FindIssueTicket(ports.cells.Tickets, "1"); found {
		t.Fatalf("tickets = %#v", ports.cells.Tickets)
	}
	if got := ports.startedIssues(); !reflect.DeepEqual(got, []string{"1", "2"}) {
		t.Fatalf("cells = %#v", got)
	}
	for _, call := range ports.calls {
		if call == "source:clean" || call == "celldir:remove" || call == "workspace:clean" {
			t.Fatalf("abandon cleaned the cell: %q", ports.calls)
		}
	}
}

func TestAbandonTicketは開始前のチケットを拒否し何も変えない(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	before := copyCellSet(ports.cells)

	err := (AbandonTicketUseCase{Cells: ports}).Execute(context.Background(), AbandonTicketInput{Issue: "1"})

	if err == nil || !strings.Contains(err.Error(), "paracell dequeue") {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(ports.cells, before) {
		t.Fatalf("rejected abandon changed the state: %#v", ports.cells)
	}
}

func TestDoneTicketは開始前のチケットとPlanとQueueEntryを消す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})

	err := (DoneTicketUseCase{Cells: ports, Clean: ports.clean()}).Execute(context.Background(), DoneTicketInput{Issue: "1"})

	if err != nil {
		t.Fatal(err)
	}
	if len(ports.cells.Tickets)+len(ports.cells.Plans.Items)+len(ports.cells.QueueEntries) != 0 || len(ports.calls) != 0 {
		t.Fatalf("cells = %#v, calls = %q", ports.cells, ports.calls)
	}
}

func TestDoneTicketはCellの片付けに失敗したらチケットとPlanを残しやり直せる(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.start(t, "1")
	ports.cleanSourceErr = errors.New("remove worktree")
	done := DoneTicketUseCase{Cells: ports, Clean: ports.clean()}

	err := done.Execute(context.Background(), DoneTicketInput{Issue: "1"})

	if !errors.Is(err, ports.cleanSourceErr) {
		t.Fatalf("error = %v", err)
	}
	if len(ports.cells.Groups) != 1 || len(ports.cells.Tickets) != 1 || len(ports.cells.Plans.Items) != 1 {
		t.Fatalf("a failed done changed the state: %#v", ports.cells)
	}
	ports.cleanSourceErr = nil
	if err := done.Execute(context.Background(), DoneTicketInput{Issue: "1"}); err != nil {
		t.Fatal(err)
	}
	if len(ports.cells.Groups)+len(ports.cells.Tickets)+len(ports.cells.Plans.Items) != 0 {
		t.Fatalf("retry left state: %#v", ports.cells)
	}
}

func TestDoneAbandonDequeue_AC3_存在しないチケットには何もせず成功する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	if _, err := ports.fork().Execute(context.Background(), ForkCellInput{Issue: "9", Template: "feat"}); err != nil {
		t.Fatal(err)
	}
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.calls = nil
	before := copyCellSet(ports.cells)

	errs := map[string]error{
		"done":    (DoneTicketUseCase{Cells: ports, Clean: ports.clean()}).Execute(context.Background(), DoneTicketInput{Issue: "9"}),
		"abandon": (AbandonTicketUseCase{Cells: ports}).Execute(context.Background(), AbandonTicketInput{Issue: "missing"}),
		"dequeue": (DequeueCellUseCase{Cells: ports}).Execute(context.Background(), DequeueCellInput{Issue: "missing"}),
	}

	for name, err := range errs {
		if err != nil {
			t.Fatalf("%s: error = %v", name, err)
		}
	}
	if !reflect.DeepEqual(ports.cells, before) || len(ports.calls) != 0 {
		t.Fatalf("state = %#v, calls = %q", ports.cells, ports.calls)
	}
}

func TestDoneAbandonDequeue_AC3_同じチケットに2回呼んでも2回目は何もせず成功する(t *testing.T) {
	for name, finish := range map[string]func(queueTestPorts) error{
		"done": func(ports queueTestPorts) error {
			return (DoneTicketUseCase{Cells: ports, Clean: ports.clean()}).Execute(context.Background(), DoneTicketInput{Issue: "1"})
		},
		"abandon": func(ports queueTestPorts) error {
			return (AbandonTicketUseCase{Cells: ports}).Execute(context.Background(), AbandonTicketInput{Issue: "1"})
		},
		"dequeue": func(ports queueTestPorts) error {
			return (DequeueCellUseCase{Cells: ports}).Execute(context.Background(), DequeueCellInput{Issue: "2"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			ports := newQueueTestPorts("a.go")
			ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
			ports.start(t, "1")
			ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Create: []string{"b.go"}})
			if err := finish(ports); err != nil {
				t.Fatal(err)
			}
			after := copyCellSet(ports.cells)

			err := finish(ports)

			if err != nil || !reflect.DeepEqual(ports.cells, after) {
				t.Fatalf("second call: err = %v, state = %#v", err, ports.cells)
			}
		})
	}
}

func TestDequeueCell_AC1_開始前のチケットとPlanを消し開始済みはエラーにする(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.start(t, "1")
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "4", Template: "feat", Create: []string{"d.go"}})
	dequeue := DequeueCellUseCase{Cells: ports}

	runningErr := dequeue.Execute(context.Background(), DequeueCellInput{Issue: "1"})
	err := dequeue.Execute(context.Background(), DequeueCellInput{Issue: "2"})

	if runningErr == nil || !strings.Contains(runningErr.Error(), "paracell done") {
		t.Fatalf("running ticket: error = %v", runningErr)
	}
	if _, found := ticket.FindIssueTicket(ports.cells.Tickets, "2"); err != nil || found {
		t.Fatalf("tickets = %#v, err = %v", ports.cells.Tickets, err)
	}
	if got := ports.plannedIssues(); !reflect.DeepEqual(got, []string{"1", "3", "4"}) {
		t.Fatalf("plans = %v", got)
	}
	if got := ports.queuedIssues(); !reflect.DeepEqual(got, []string{"1", "3", "4"}) {
		t.Fatalf("queue entries = %v", got)
	}
	if got := ports.startedIssues(); !reflect.DeepEqual(got, []string{"1"}) {
		t.Fatalf("dequeue forked: %#v", got)
	}
}

func TestDequeueCell_AC4_依存しているPlanがあれば拒否し依存しているissueを表示する(t *testing.T) {
	ports := newQueueTestPorts()
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Create: []string{"new.go"}})
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"new.go"}})
	ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Modify: []string{"new.go"}})
	before := copyCellSet(ports.cells)

	err := (DequeueCellUseCase{Cells: ports}).Execute(context.Background(), DequeueCellInput{Issue: "1"})

	if !errors.Is(err, plan.ErrHasDependents) || !strings.Contains(err.Error(), "issues 2, 3") {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(ports.cells, before) {
		t.Fatalf("rejected dequeue changed the state: %#v", ports.cells)
	}
}

func TestAbandonTicket_AC4_依存しているPlanがあれば拒否し依存しているissueを表示する(t *testing.T) {
	ports := newQueueTestPorts()
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Create: []string{"new.go"}})
	ports.start(t, "1")
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"new.go"}})
	before := copyCellSet(ports.cells)

	err := (AbandonTicketUseCase{Cells: ports}).Execute(context.Background(), AbandonTicketInput{Issue: "1"})

	if !errors.Is(err, plan.ErrHasDependents) || !strings.Contains(err.Error(), "issues 2") {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(ports.cells, before) {
		t.Fatalf("rejected abandon changed the state: %#v", ports.cells)
	}
}

func TestDoneTicket_AC2_依存しているPlanがあっても外し後続を開始できるようにする(t *testing.T) {
	ports := newQueueTestPorts()
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Create: []string{"new.go"}})
	ports.start(t, "1")
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"new.go"}})

	err := (DoneTicketUseCase{Cells: ports, Clean: ports.clean()}).Execute(context.Background(), DoneTicketInput{Issue: "1"})

	if err != nil {
		t.Fatal(err)
	}
	ports.start(t, "2")
}

func TestStartTicketはForkが失敗したらエラーを返しCellGroupがあれば開始済みとして残す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.createSourceErr = errors.New("create source")

	output, err := ports.startTicket("1")

	if !errors.Is(err, ports.createSourceErr) || output.Started {
		t.Fatalf("output = %#v, err = %v", output, err)
	}
	group, ok := ports.groupForIssue("1")
	if !ok || group.Creation().Status() != cell.CreationFailed || group.TicketID() != ports.ticketOf(t, "1").ID {
		t.Fatalf("group = %#v, ticket = %#v", group, ports.ticketOf(t, "1"))
	}
	ports.createSourceErr = nil
	waiting := ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Modify: []string{"a.go"}})
	if !reflect.DeepEqual(waiting.BlockedBy, []string{"1"}) {
		t.Fatalf("output = %#v", waiting)
	}
	if _, err := ports.startTicket("3"); err == nil || !strings.Contains(err.Error(), "waits for issues 1") {
		t.Fatalf("a failed Cell released its successors: %v", err)
	}
	if again, err := ports.startTicket("1"); err != nil || again.Started {
		t.Fatalf("output = %#v, err = %v", again, err)
	}
}

func TestStartTicketは開始前に失敗したチケットをもう一度呼ぶとやり直す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.configErr = errors.New("config is broken")

	output, err := ports.startTicket("1")

	if !errors.Is(err, ports.configErr) || output.Started {
		t.Fatalf("output = %#v, err = %v", output, err)
	}
	if _, ok := ports.groupForIssue("1"); ok || len(ports.queuedIssues()) != 1 {
		t.Fatal("a fork failing before the CellGroup started the ticket")
	}
	ports.configErr = nil
	ports.start(t, "1")
}

func TestForkCellはチケットを持たずキューに入らない(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})

	forked, err := ports.fork().Execute(context.Background(), ForkCellInput{Issue: "2", Template: "feat"})

	if err != nil {
		t.Fatal(err)
	}
	if group := ports.groupOf(t, forked); group.TicketID() != "" {
		t.Fatalf("fork set TicketID: %#v", group)
	}
	if got := ports.queuedIssues(); !reflect.DeepEqual(got, []string{"1"}) || len(ports.cells.Tickets) != 1 {
		t.Fatalf("fork changed the queue: %#v", got)
	}
}

func TestEnqueueCellは宣言されたパスでPlanを登録する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.writePlan("1", []string{"a.go"}, []string{"b.go"})

	output, err := ports.enqueueUseCase().Execute(context.Background(), EnqueueCellInput{Issue: "1", Title: "title", Template: "feat"})

	if err != nil {
		t.Fatal(err)
	}
	item, _ := ports.cells.Plans.Plan(output.Ticket.ID)
	var modify, create []string
	for _, path := range item.Modify {
		modify = append(modify, path.Value)
	}
	for _, path := range item.Create {
		create = append(create, path.Value)
	}
	if !reflect.DeepEqual(modify, []string{"a.go"}) || !reflect.DeepEqual(create, []string{"b.go"}) {
		t.Fatalf("plan = %#v", item)
	}
}

func TestEnqueueCellは宣言がなければissueつきのエラーにし何も登録しない(t *testing.T) {
	ports := newQueueTestPorts("a.go")

	_, err := ports.enqueueUseCase().Execute(context.Background(), EnqueueCellInput{Issue: "1", Title: "title", Template: "feat"})

	if err == nil || !strings.HasPrefix(err.Error(), "declared paths of issue 1:") {
		t.Fatalf("error = %v", err)
	}
	if len(ports.cells.Tickets) != 0 || len(ports.cells.Plans.Items) != 0 || len(ports.cells.Groups) != 0 {
		t.Fatalf("state changed: %#v", ports.cells)
	}
}

func TestEnqueueCellはワークスペースのファイルでない宣言パスをissueつきで拒否する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.writePlan("1", []string{"/a.go"}, nil)

	_, err := ports.enqueueUseCase().Execute(context.Background(), EnqueueCellInput{Issue: "1", Title: "title", Template: "feat"})

	if err == nil || !strings.HasPrefix(err.Error(), "declared paths of issue 1:") || !strings.Contains(err.Error(), `"/a.go"`) {
		t.Fatalf("error = %v", err)
	}
	if len(ports.cells.Tickets) != 0 {
		t.Fatalf("state changed: %#v", ports.cells)
	}
}

func pathsOf(t *testing.T, values []string) []plan.WorkspacePath {
	t.Helper()
	var paths []plan.WorkspacePath
	for _, value := range values {
		path, err := plan.NewWorkspacePath(value)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	return paths
}

func planTicket(t *testing.T, set *CellSet, ticketID string, modify []string, create []string) {
	t.Helper()
	item, err := plan.NewPlan(ticketID, modify, create)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := set.Plans.Add(item, plan.NewExistingPaths(pathsOf(t, modify))); err != nil {
		t.Fatal(err)
	}
}

func indexOf(calls []string, call string, last bool) int {
	found := -1
	for i, current := range calls {
		if current == call {
			if !last {
				return i
			}
			found = i
		}
	}
	return found
}

func TestEnqueueCell_AC2_同じ内容で2回登録すると2回目は何も変えず同じチケットと待ち先を返す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	first := ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Prefix: "fix", Modify: []string{"a.go"}, Create: []string{"b.go"}})
	before := copyCellSet(ports.cells)

	second := ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Prefix: "fix", Modify: []string{"./a.go"}, Create: []string{"b.go"}})

	if second.Ticket != ports.ticketOf(t, "2") || second.Ticket.ID != first.Ticket.ID || !reflect.DeepEqual(second.BlockedBy, []string{"1"}) {
		t.Fatalf("first = %#v, second = %#v", first, second)
	}
	if !reflect.DeepEqual(ports.cells, before) {
		t.Fatalf("second enqueue changed the state: %#v", ports.cells)
	}
}

func TestEnqueueCell_AC2_開始済みのチケットを同じ内容で登録しても何も変えず成功する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.start(t, "1")
	before := copyCellSet(ports.cells)

	output := ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})

	if output.Ticket.ID != ports.ticketOf(t, "1").ID || len(output.BlockedBy) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if !reflect.DeepEqual(ports.cells, before) {
		t.Fatalf("enqueue changed the state: %#v", ports.cells)
	}
}

func TestEnqueueCell_AC2_同じissueでも内容が違えば今までどおり拒否し何も変えない(t *testing.T) {
	original := queueInput{Issue: "1", Title: "title", Template: "feat", Modify: []string{"a.go"}}
	cases := map[string]queueInput{
		"title":    {Issue: "1", Title: "other title", Template: "feat", Modify: []string{"a.go"}},
		"template": {Issue: "1", Title: "title", Template: "other", Modify: []string{"a.go"}},
		"prefix":   {Issue: "1", Title: "title", Template: "feat", Prefix: "fix", Modify: []string{"a.go"}},
		"command":  {Issue: "1", Title: "title", Template: "feat", Command: "codex", Modify: []string{"a.go"}},
		"modify":   {Issue: "1", Title: "title", Template: "feat", Modify: []string{"a.go", "b.go"}},
		"create":   {Issue: "1", Title: "title", Template: "feat", Modify: []string{"a.go"}, Create: []string{"c.go"}},
		"kind":     {Issue: "1", Title: "title", Template: "feat", Create: []string{"a.go"}},
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			ports := newQueueTestPorts("a.go", "b.go")
			ports.config = newTwoTemplateConfig(t)
			ports.enqueue(t, original)
			before := copyCellSet(ports.cells)

			_, err := ports.enqueueUseCase().Execute(context.Background(), ports.declare(input))

			if err == nil || !strings.Contains(err.Error(), "already has a ticket") {
				t.Fatalf("error = %v", err)
			}
			if !reflect.DeepEqual(ports.cells, before) {
				t.Fatalf("rejected enqueue changed the state: %#v", ports.cells)
			}
		})
	}
}

func TestStartTicket_AC3_headlessで開始するとWorkspaceを起動せずにSourceとコンテナを用意する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	containerPorts := newContainerTemplatePorts(t, "app")
	ports.config, ports.createWorkspaceErr = containerPorts.config, containerPorts.createWorkspaceErr
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})

	ports.startWithInput(t, StartTicketInput{Issue: "1", Headless: true})

	if len(ports.cells.Commanders) != 1 || ports.cells.Commanders[0].Workspace().Driver() != string(template.Headless) {
		t.Fatalf("commanders = %#v", ports.cells.Commanders)
	}
	group, _ := ports.groupForIssue("1")
	if group.Creation().Status() != cell.CreationReady {
		t.Fatalf("creation = %#v", group.Creation())
	}
	if indexOf(ports.calls, "source:create", false) < 0 || indexOf(ports.calls, "containers:create", false) < 0 || len(ports.containerResources.Items()) != 1 {
		t.Fatalf("calls = %q", ports.calls)
	}
	if indexOf(ports.calls, "factory:workspace:headless", false) < 0 || indexOf(ports.calls, "workspace:create", false) >= 0 {
		t.Fatalf("headless start created a workspace: %q", ports.calls)
	}
}

func TestDoneTicket_AC3_headlessで開始したCellをWorkspaceを消さずに片付けチケットとPlanを消す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.startWithInput(t, StartTicketInput{Issue: "1", Headless: true})
	ports.calls = nil

	err := (DoneTicketUseCase{Cells: ports, Clean: ports.clean()}).Execute(context.Background(), DoneTicketInput{Issue: "1"})

	if err != nil {
		t.Fatal(err)
	}
	if len(ports.cells.Groups)+len(ports.cells.Commanders)+len(ports.cells.Tickets)+len(ports.cells.Plans.Items) != 0 {
		t.Fatalf("done left state: %#v", ports.cells)
	}
	if indexOf(ports.calls, "source:clean", false) < 0 || indexOf(ports.calls, "celldir:remove", false) < 0 || indexOf(ports.calls, "workspace:clean", false) >= 0 {
		t.Fatalf("calls = %q", ports.calls)
	}
}

func TestAbandonTicket_AC3_headlessで開始したCellのチケットとPlanを消しCellを残す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.startWithInput(t, StartTicketInput{Issue: "1", Headless: true})
	ports.calls = nil

	err := (AbandonTicketUseCase{Cells: ports}).Execute(context.Background(), AbandonTicketInput{Issue: "1"})

	if err != nil {
		t.Fatal(err)
	}
	if len(ports.cells.Tickets)+len(ports.cells.Plans.Items) != 0 || len(ports.cells.Groups) != 1 || len(ports.calls) != 0 {
		t.Fatalf("state = %#v, calls = %q", ports.cells, ports.calls)
	}
}

func TestCleanCell_AC3_headlessで開始したCellのSourceとディレクトリを消しWorkspaceは消さない(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.startWithInput(t, StartTicketInput{Issue: "1", Headless: true})
	group, _ := ports.groupForIssue("1")
	ports.calls = nil

	err := ports.clean().Execute(context.Background(), CleanCellInput{Cell: group.ID()})

	if err != nil {
		t.Fatal(err)
	}
	if len(ports.cells.Groups)+len(ports.cells.Commanders) != 0 || len(ports.cells.Tickets) != 1 {
		t.Fatalf("state = %#v", ports.cells)
	}
	if indexOf(ports.calls, "source:clean", false) < 0 || indexOf(ports.calls, "celldir:remove", false) < 0 || indexOf(ports.calls, "workspace:clean", false) >= 0 {
		t.Fatalf("calls = %q", ports.calls)
	}
}

func TestEnterCell_AC3_headlessで開始したCellにはWorkspaceがないことを伝える(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.startWithInput(t, StartTicketInput{Issue: "1", Headless: true})
	ports.calls = nil

	_, err := (EnterCellUseCase{Cells: ports, WorkspaceFactory: ports}).Execute(context.Background(), EnterCellInput{Cell: "1"})

	if err == nil || !strings.Contains(err.Error(), "cell 1 has no workspace because its workspace driver is headless") {
		t.Fatalf("error = %v", err)
	}
	if indexOf(ports.calls, "workspace:enter-command:1", false) >= 0 {
		t.Fatalf("calls = %q", ports.calls)
	}
}

func TestStartTicket_AC4_headlessを指定しなければ今までどおり設定のWorkspaceを起動する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})

	ports.start(t, "1")

	if len(ports.cells.Commanders) != 1 || ports.cells.Commanders[0].Workspace().Driver() != string(template.Tmux) {
		t.Fatalf("commanders = %#v", ports.cells.Commanders)
	}
	if indexOf(ports.calls, "factory:workspace:tmux", false) < 0 || indexOf(ports.calls, "workspace:create", false) < 0 {
		t.Fatalf("calls = %q", ports.calls)
	}
	group, _ := ports.groupForIssue("1")
	if ports.workspaceResource.Name() != group.WorkspaceName() {
		t.Fatalf("workspace resource = %#v", ports.workspaceResource)
	}
}

func newTwoTemplateConfig(t *testing.T) template.Templates {
	t.Helper()
	commander, err := template.NewCommanderCellSpec("workspace", template.NewWorkspaceTemplate(nil))
	if err != nil {
		t.Fatal(err)
	}
	var items []template.Template
	for _, name := range []string{"feat", "other"} {
		item, err := template.NewUnresolvedTemplate(name, &commander, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	templates, err := template.NewTemplates("myapp", items, template.Tmux, template.None, template.Git, template.NoNotification, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return templates
}

func TestStartTicket_AC4_待っているチケットの拒否はplan_ErrBlockedで判別できる(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"a.go"}})

	_, err := ports.startTicket("2")

	if !errors.Is(err, plan.ErrBlocked) {
		t.Fatalf("error = %v, want plan.ErrBlocked", err)
	}
}

func TestStartTicket_AC4_計画のないチケットの拒否はplan_ErrBlockedにしない(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.cells.Plans = plan.NewPlans()

	_, err := ports.startTicket("1")

	if err == nil || errors.Is(err, plan.ErrBlocked) {
		t.Fatalf("error = %v, want an error that is not plan.ErrBlocked", err)
	}
}
