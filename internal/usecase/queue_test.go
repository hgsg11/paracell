package usecase

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

type fakeFiles struct {
	existing map[string]bool
	contents map[string]string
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

func (f fakeFiles) ReadFile(_ context.Context, path plan.WorkspacePath) (string, bool, error) {
	content, ok := f.contents[path.Value]
	return content, ok, nil
}

type queueInput struct {
	Issue    string
	Title    string
	Template string
	Prefix   string
	Modify   []string
	Create   []string
}

type queueTestPorts struct {
	*fakePorts
	ids   *sequenceIDGenerator
	files fakeFiles
}

func newQueueTestPorts(files ...string) queueTestPorts {
	ports := queueTestPorts{fakePorts: newFakePorts(), ids: &sequenceIDGenerator{}, files: fakeFiles{existing: map[string]bool{}, contents: map[string]string{}}}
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
	var content strings.Builder
	for _, path := range input.Modify {
		content.WriteString("modify " + path + "\n")
	}
	for _, path := range input.Create {
		content.WriteString("create " + path + "\n")
	}
	p.writePlan(input.Issue, content.String())
	title := input.Title
	if title == "" {
		title = "title of " + input.Issue
	}
	return EnqueueCellInput{Issue: input.Issue, Title: title, Template: input.Template, Prefix: input.Prefix}
}

func (p queueTestPorts) writePlan(issue string, content string) {
	p.files.contents[".paracell/plans/"+issue+".paths"] = content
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

func (p queueTestPorts) sync(t *testing.T) SyncCellsOutput {
	t.Helper()
	output, err := (SyncCellsUseCase{Config: p, Cells: p, Clean: p.clean(), Fork: p.fork()}).Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return output
}

func (p queueTestPorts) startedIssues() []string {
	var issues []string
	for _, group := range p.cells.Groups {
		issues = append(issues, group.Issue)
	}
	return issues
}

func (p queueTestPorts) groupForIssue(issue string) (cell.CellGroup, bool) {
	for _, group := range p.cells.Groups {
		if group.Issue == issue {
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

func startedTicketIssues(started []ticket.DevelopmentTicket) []string {
	var issues []string
	for _, t := range started {
		issues = append(issues, t.Issue)
	}
	return issues
}

func TestEnqueueCell_AC5_チケットとPlanとQueueEntryを一度に登録しCellは作らない(t *testing.T) {
	ports := newQueueTestPorts("a.go")

	output := ports.enqueue(t, queueInput{Issue: "1", Title: "  開発チケット\tを導入 ", Template: "feat", Modify: []string{"a.go"}, Create: []string{"b.go"}})

	if output.Ticket.ID == "" || output.Ticket.Status != ticket.Waiting || len(output.BlockedBy) != 0 {
		t.Fatalf("output = %#v", output)
	}
	stored := ports.ticketOf(t, "1")
	if stored.Status != ticket.Waiting || stored.Title != "開発チケット を導入" || stored.Version != 1 {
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

func TestEnqueueCellは同じissueの終わっていないチケットやCellがあれば拒否する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-x", "9", "feat"})
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	before := copyCellSet(ports.cells)

	_, ticketErr := ports.enqueueUseCase().Execute(context.Background(), ports.declare(queueInput{Issue: "9", Template: "feat", Modify: []string{"a.go"}}))
	_, waitingErr := ports.enqueueUseCase().Execute(context.Background(), ports.declare(queueInput{Issue: "1", Template: "feat", Create: []string{"z.go"}}))

	if ticketErr == nil || !strings.Contains(ticketErr.Error(), "open ticket") {
		t.Fatalf("implementing ticket: error = %v", ticketErr)
	}
	if waitingErr == nil || !strings.Contains(waitingErr.Error(), "open ticket") {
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

func TestEnqueueCellは実装対象外になったissueをもう一度登録できる(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	if _, err := (DequeueCellUseCase{Cells: ports}).Execute(context.Background(), DequeueCellInput{Issue: "1"}); err != nil {
		t.Fatal(err)
	}

	output := ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})

	if len(ports.cells.Tickets) != 2 || ports.cells.Tickets[0].Status != ticket.Excluded || output.Ticket.Status != ticket.Waiting {
		t.Fatalf("tickets = %#v", ports.cells.Tickets)
	}
}

func TestSync_AC6_開始できるチケットのQueueEntryからCellを作りentryを消して実装中にする(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Create: []string{"c.go"}})
	first := ports.ticketOf(t, "1")

	synced := ports.sync(t)

	if got := startedTicketIssues(synced.Started); !reflect.DeepEqual(got, []string{"1", "3"}) {
		t.Fatalf("started = %v", got)
	}
	group, ok := ports.groupForIssue("1")
	if !ok || group.TicketID != first.ID || group.Template != "feat" || group.Creation.Status != cell.CreationReady {
		t.Fatalf("group = %#v", group)
	}
	if ports.ticketOf(t, "1").Status != ticket.Implementing || ports.ticketOf(t, "3").Status != ticket.Implementing || ports.ticketOf(t, "2").Status != ticket.Waiting {
		t.Fatalf("tickets = %#v", ports.cells.Tickets)
	}
	if got := ports.queuedIssues(); !reflect.DeepEqual(got, []string{"2"}) {
		t.Fatalf("queue entries = %v", got)
	}
	if got := ports.plannedIssues(); !reflect.DeepEqual(got, []string{"1", "2", "3"}) {
		t.Fatalf("plans = %v", got)
	}
	if again := ports.sync(t); len(again.Started) != 0 {
		t.Fatalf("second sync started again: %#v", again.Started)
	}
}

func TestMarkCellMergedとAbandonedはPlanを外し次のSyncが待っていたチケットをSequence順に開始する(t *testing.T) {
	for _, mark := range []string{"merged", "abandon"} {
		t.Run(mark, func(t *testing.T) {
			ports := newQueueTestPorts("a.go", "b.go")
			ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go", "b.go"}})
			ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"b.go"}})
			ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Modify: []string{"a.go"}})
			ports.enqueue(t, queueInput{Issue: "4", Template: "feat", Modify: []string{"a.go"}})
			ports.sync(t)

			var err error
			if mark == "merged" {
				_, err = (MarkCellMergedUseCase{Cells: ports}).Execute(context.Background(), MarkCellMergedInput{Cell: "1"})
			} else {
				_, err = (MarkCellAbandonedUseCase{Cells: ports}).Execute(context.Background(), MarkCellAbandonedInput{Cell: "1"})
			}
			if err != nil {
				t.Fatal(err)
			}
			synced := ports.sync(t)

			want, cleaned, status := []string{"1", "2", "3"}, []string(nil), ticket.Excluded
			if mark == "merged" {
				want, cleaned, status = []string{"2", "3"}, []string{"1"}, ticket.Merged
			}
			if ports.ticketOf(t, "1").Status != status {
				t.Fatalf("ticket = %#v", ports.ticketOf(t, "1"))
			}
			if got := ports.startedIssues(); !reflect.DeepEqual(got, want) {
				t.Fatalf("cells = %#v", got)
			}
			if !reflect.DeepEqual(synced.Cleaned, cleaned) {
				t.Fatalf("cleaned = %#v", synced.Cleaned)
			}
			if got := startedTicketIssues(synced.Started); !reflect.DeepEqual(got, []string{"2", "3"}) {
				t.Fatalf("started = %v", got)
			}
			if got := ports.plannedIssues(); !reflect.DeepEqual(got, []string{"2", "3", "4"}) {
				t.Fatalf("plans = %v", got)
			}
		})
	}
}

func TestMarkCellは終端のチケットを動かさず保存しない(t *testing.T) {
	marks := map[string]func(*fakePorts) error{
		"review": func(ports *fakePorts) error {
			_, err := (MarkCellInReviewUseCase{Cells: ports}).Execute(context.Background(), MarkCellInReviewInput{Cell: "123"})
			return err
		},
		"implement": func(ports *fakePorts) error {
			_, err := (MarkCellInProgressUseCase{Cells: ports}).Execute(context.Background(), MarkCellInProgressInput{Cell: "123"})
			return err
		},
		"merged": func(ports *fakePorts) error {
			_, err := (MarkCellMergedUseCase{Cells: ports}).Execute(context.Background(), MarkCellMergedInput{Cell: "123"})
			return err
		},
		"abandon": func(ports *fakePorts) error {
			_, err := (MarkCellAbandonedUseCase{Cells: ports}).Execute(context.Background(), MarkCellAbandonedInput{Cell: "123"})
			return err
		},
	}
	for _, terminal := range []ticket.TicketStatus{ticket.Merged, ticket.Excluded} {
		for name, mark := range marks {
			ports := newFakePorts()
			ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "feat"})
			ports.setTicketStatus(t, "123", terminal)

			err := mark(ports)

			if err == nil || !strings.Contains(err.Error(), "cannot move") {
				t.Fatalf("%s on %s: error = %v", name, terminal, err)
			}
			if stored := ports.ticketOf(t, "123"); stored.Status != terminal || stored.Version != 1 {
				t.Fatalf("%s on %s: stored = %#v", name, terminal, stored)
			}
		}
	}
}

func TestMarkCellInReviewとInProgressはチケットのステータスを行き来させる(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "feat"}, [3]string{"cell-2", "456", "feat"})

	reviewed, reviewErr := (MarkCellInReviewUseCase{Cells: ports}).Execute(context.Background(), MarkCellInReviewInput{Cell: "456"})
	implementing, implementErr := (MarkCellInProgressUseCase{Cells: ports}).Execute(context.Background(), MarkCellInProgressInput{Cell: "group-cell-2"})

	if reviewErr != nil || reviewed.Status != ticket.InReview {
		t.Fatalf("review = %#v, %v", reviewed, reviewErr)
	}
	if implementErr != nil || implementing.Status != ticket.Implementing || ports.ticketOf(t, "456").Version != 3 {
		t.Fatalf("implement = %#v, %v, stored = %#v", implementing, implementErr, ports.ticketOf(t, "456"))
	}
	if other := ports.ticketOf(t, "123"); other.Status != ticket.Implementing || other.Version != 1 {
		t.Fatalf("another ticket changed: %#v", other)
	}
}

func TestMarkCellはチケットのないForkのCellを動かさない(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	if _, err := ports.fork().Execute(context.Background(), ForkCellInput{Issue: "9", Template: "feat"}); err != nil {
		t.Fatal(err)
	}

	_, err := (MarkCellMergedUseCase{Cells: ports}).Execute(context.Background(), MarkCellMergedInput{Cell: "9"})

	if err == nil || !strings.Contains(err.Error(), "without a ticket") {
		t.Fatalf("error = %v", err)
	}
}

func TestDequeueCellは実装待機のチケットを実装対象外にし実装中はエラーにする(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.sync(t)
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "4", Template: "feat", Create: []string{"d.go"}})
	dequeue := DequeueCellUseCase{Cells: ports}

	_, runningErr := dequeue.Execute(context.Background(), DequeueCellInput{Issue: "1"})
	_, missingErr := dequeue.Execute(context.Background(), DequeueCellInput{Issue: "missing"})
	excluded, err := dequeue.Execute(context.Background(), DequeueCellInput{Issue: "2"})

	if runningErr == nil || !strings.Contains(runningErr.Error(), "paracell merged") {
		t.Fatalf("running ticket: error = %v", runningErr)
	}
	if missingErr == nil || !strings.Contains(missingErr.Error(), "not found") {
		t.Fatalf("missing ticket: error = %v", missingErr)
	}
	if err != nil || excluded.Issue != "2" || excluded.Status != ticket.Excluded || ports.ticketOf(t, "2").Status != ticket.Excluded {
		t.Fatalf("excluded = %#v, err = %v", excluded, err)
	}
	if got := ports.plannedIssues(); !reflect.DeepEqual(got, []string{"1", "3", "4"}) {
		t.Fatalf("plans = %v", got)
	}
	if got := ports.queuedIssues(); !reflect.DeepEqual(got, []string{"3", "4"}) {
		t.Fatalf("queue entries = %v", got)
	}
	if got := ports.startedIssues(); !reflect.DeepEqual(got, []string{"1"}) {
		t.Fatalf("dequeue forked: %#v", got)
	}
}

func TestDequeueCell_AC8_依存しているPlanがあれば拒否し依存しているissueを表示する(t *testing.T) {
	ports := newQueueTestPorts()
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Create: []string{"new.go"}})
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"new.go"}})
	ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Modify: []string{"new.go"}})
	before := copyCellSet(ports.cells)

	_, err := (DequeueCellUseCase{Cells: ports}).Execute(context.Background(), DequeueCellInput{Issue: "1"})

	if !errors.Is(err, plan.ErrHasDependents) || !strings.Contains(err.Error(), "issues 2, 3") {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(ports.cells, before) {
		t.Fatalf("rejected dequeue changed the state: %#v", ports.cells)
	}
}

func TestAbandon_AC8_依存しているPlanがあれば拒否し依存しているissueを表示する(t *testing.T) {
	ports := newQueueTestPorts()
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Create: []string{"new.go"}})
	ports.sync(t)
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"new.go"}})
	before := copyCellSet(ports.cells)

	_, err := (MarkCellAbandonedUseCase{Cells: ports}).Execute(context.Background(), MarkCellAbandonedInput{Cell: "1"})

	if !errors.Is(err, plan.ErrHasDependents) || !strings.Contains(err.Error(), "issues 2") {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(ports.cells, before) {
		t.Fatalf("rejected abandon changed the state: %#v", ports.cells)
	}
}

func TestMarkCellMergedは依存しているPlanがあっても外し後続を開始できるようにする(t *testing.T) {
	ports := newQueueTestPorts()
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Create: []string{"new.go"}})
	ports.sync(t)
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"new.go"}})

	_, err := (MarkCellMergedUseCase{Cells: ports}).Execute(context.Background(), MarkCellMergedInput{Cell: "1"})
	synced := ports.sync(t)

	if err != nil {
		t.Fatal(err)
	}
	if got := startedTicketIssues(synced.Started); !reflect.DeepEqual(got, []string{"2"}) {
		t.Fatalf("started = %v", got)
	}
}

func TestSyncはForkが失敗したチケットを報告しCellGroupがあれば実装中として残す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Create: []string{"b.go"}})
	ports.createSourceErr = errors.New("create source")

	output, err := (SyncCellsUseCase{Config: ports, Cells: ports, Clean: ports.clean(), Fork: ports.fork()}).Execute(context.Background())

	if !errors.Is(err, ports.createSourceErr) {
		t.Fatalf("error = %v", err)
	}
	if len(output.Failed) != 2 || output.Failed[0].Ticket.Issue != "1" || output.Failed[1].Ticket.Issue != "2" || len(output.Started) != 0 {
		t.Fatalf("output = %#v", output)
	}
	group, ok := ports.groupForIssue("1")
	if !ok || group.Creation.Status != cell.CreationFailed || ports.ticketOf(t, "1").Status != ticket.Implementing {
		t.Fatalf("group = %#v, ticket = %#v", group, ports.ticketOf(t, "1"))
	}
	ports.createSourceErr = nil
	waiting := ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Modify: []string{"a.go"}})
	if !reflect.DeepEqual(waiting.BlockedBy, []string{"1"}) {
		t.Fatalf("output = %#v", waiting)
	}
	if synced := ports.sync(t); len(synced.Started) != 0 {
		t.Fatalf("a failed Cell released its successors: %#v", synced)
	}
}

func TestSyncは開始前に失敗したチケットを次の実行でやり直す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.configErr = errors.New("config is broken")

	output, err := (SyncCellsUseCase{Config: ports, Cells: ports, Clean: ports.clean(), Fork: ports.fork()}).Execute(context.Background())

	if !errors.Is(err, ports.configErr) || len(output.Failed) != 1 {
		t.Fatalf("output = %#v, err = %v", output, err)
	}
	if _, ok := ports.groupForIssue("1"); ok || ports.ticketOf(t, "1").Status != ticket.Waiting {
		t.Fatal("a fork failing before the CellGroup started the ticket")
	}
	ports.configErr = nil
	if synced := ports.sync(t); len(synced.Started) != 1 || synced.Started[0].Issue != "1" {
		t.Fatalf("output = %#v", synced)
	}
}

func TestForkCellはチケットを持たずキューに入らない(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})

	forked, err := ports.fork().Execute(context.Background(), ForkCellInput{Issue: "2", Template: "feat"})

	if err != nil {
		t.Fatal(err)
	}
	if group := ports.groupOf(t, forked); group.TicketID != "" {
		t.Fatalf("fork set TicketID: %#v", group)
	}
	if got := ports.queuedIssues(); !reflect.DeepEqual(got, []string{"1"}) || len(ports.cells.Tickets) != 1 {
		t.Fatalf("fork changed the queue: %#v", got)
	}
}

func TestEnqueueCellは宣言ファイルのパスでPlanを登録する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.writePlan("1", "# plan\nmodify a.go\ncreate b.go\n")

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

func TestEnqueueCellは宣言ファイルがなければエラーにし何も登録しない(t *testing.T) {
	ports := newQueueTestPorts("a.go")

	_, err := ports.enqueueUseCase().Execute(context.Background(), EnqueueCellInput{Issue: "1", Title: "title", Template: "feat"})

	if err == nil || !strings.Contains(err.Error(), ".paracell/plans/1.paths does not exist") {
		t.Fatalf("error = %v", err)
	}
	if len(ports.cells.Tickets) != 0 || len(ports.cells.Plans.Items) != 0 || len(ports.cells.Groups) != 0 {
		t.Fatalf("state changed: %#v", ports.cells)
	}
}

func TestEnqueueCellは宣言の誤りを宣言ファイルのパスつきで拒否する(t *testing.T) {
	cases := map[string]string{
		"empty":    "# nothing\n",
		"absolute": "modify /a.go\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			ports := newQueueTestPorts("a.go")
			ports.writePlan("1", content)

			_, err := ports.enqueueUseCase().Execute(context.Background(), EnqueueCellInput{Issue: "1", Title: "title", Template: "feat"})

			if err == nil || !strings.HasPrefix(err.Error(), ".paracell/plans/1.paths") {
				t.Fatalf("error = %v", err)
			}
			if len(ports.cells.Tickets) != 0 {
				t.Fatalf("state changed: %#v", ports.cells)
			}
		})
	}
}
