package usecase

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
)

// fakeFiles reports the listed workspace paths as present on disk.
type fakeFiles map[string]bool

func (f fakeFiles) ExistingPaths(_ context.Context, paths []queue.WorkspacePath) (queue.ExistingPaths, error) {
	var existing []queue.WorkspacePath
	for _, path := range paths {
		if f[path.Value] {
			existing = append(existing, path)
		}
	}
	return queue.NewExistingPaths(existing), nil
}

// errMissingPlan is what fakePlans returns for an issue without a declaration.
var errMissingPlan = errors.New("change plan file does not exist")

// fakePlans returns the declaration written for each issue. An issue without
// one fails like a missing declaration file.
type fakePlans map[string]ChangePlanDeclaration

func (f fakePlans) ReadChangePlan(_ context.Context, issue string) (ChangePlanDeclaration, error) {
	declaration, ok := f[issue]
	if !ok {
		return ChangePlanDeclaration{}, fmt.Errorf("issue %s: %w", issue, errMissingPlan)
	}
	return declaration, nil
}

// queueInput is an enqueue input together with the paths its declaration
// file holds.
type queueInput struct {
	Issue    string
	Template string
	Prefix   string
	Modify   []string
	Create   []string
}

type queueTestPorts struct {
	*fakePorts
	ids   *sequenceIDGenerator
	files fakeFiles
	plans fakePlans
}

func newQueueTestPorts(files ...string) queueTestPorts {
	ports := queueTestPorts{fakePorts: newFakePorts(), ids: &sequenceIDGenerator{}, files: fakeFiles{}, plans: fakePlans{}}
	for _, file := range files {
		ports.files[file] = true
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

// declare writes the declaration of the input and returns the input to enqueue it.
func (p queueTestPorts) declare(input queueInput) EnqueueCellInput {
	p.plans[input.Issue] = ChangePlanDeclaration{Source: ".paracell/plans/" + input.Issue + ".paths", Modify: input.Modify, Create: input.Create}
	return EnqueueCellInput{Issue: input.Issue, Template: input.Template, Prefix: input.Prefix}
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
	return EnqueueCellUseCase{Config: p, Cells: p, Files: p.files, Plans: p.plans, IDs: p.ids}
}

// sync runs paracell sync without a review provider, so it only starts entries.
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

func (p queueTestPorts) queuedIssues() []string {
	var issues []string
	for _, entry := range p.cells.Queue.Entries {
		issues = append(issues, entry.Issue)
	}
	return issues
}

func TestEnqueueCellはぶつからなければすぐ開始できると返しCellは作らない(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	output := ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}, Create: []string{"b.go"}})
	if output.Entry.ID == "" || len(output.BlockedBy) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if len(ports.cells.Groups) != 0 {
		t.Fatalf("queue forked: %#v", ports.cells.Groups)
	}
	synced := ports.sync(t)
	group, ok := ports.groupForIssue("1")
	if !ok || group.QueueEntryID != output.Entry.ID || group.Creation.Status != cell.CreationReady {
		t.Fatalf("group = %#v, entry = %#v", group, output.Entry)
	}
	if len(synced.Started) != 1 || synced.Started[0].Issue != "1" {
		t.Fatalf("started = %#v", synced.Started)
	}
	if len(ports.cells.Queue.Entries) != 1 {
		t.Fatalf("a running entry must stay in the queue: %#v", ports.cells.Queue)
	}
}

func TestEnqueueCellは重なる先行エントリがあれば待つ相手を返す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	output := ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"a.go"}})
	if !reflect.DeepEqual(output.BlockedBy, []string{"1"}) {
		t.Fatalf("output = %#v", output)
	}
	disjoint := ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Create: []string{"c.go"}})
	if len(disjoint.BlockedBy) != 0 {
		t.Fatalf("disjoint entry waits: %#v", disjoint)
	}
	ports.sync(t)
	if got := ports.startedIssues(); !reflect.DeepEqual(got, []string{"1", "3"}) {
		t.Fatalf("cells = %#v", got)
	}
}

func TestEnqueueCellは形式の誤りとTemplateとPrefixをキューに入れる前に拒否する(t *testing.T) {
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
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			ports := newQueueTestPorts("a.go")
			if _, err := ports.enqueueUseCase().Execute(context.Background(), ports.declare(input)); err == nil {
				t.Fatal("invalid input accepted")
			}
			if len(ports.cells.Queue.Entries) != 0 || len(ports.cells.Groups) != 0 {
				t.Fatalf("state changed: %#v", ports.cells)
			}
		})
	}
}

func TestEnqueueCellは同じissueのエントリやCellがあれば拒否する(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-x", "9", "feat"})
	if _, err := ports.enqueueUseCase().Execute(context.Background(), ports.declare(queueInput{Issue: "9", Template: "feat", Modify: []string{"a.go"}})); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing Cell: error = %v", err)
	}
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"a.go"}})
	if _, err := ports.enqueueUseCase().Execute(context.Background(), ports.declare(queueInput{Issue: "2", Template: "feat", Create: []string{"z.go"}})); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing entry: error = %v", err)
	}
}

func TestEnqueueCellは同じCell名になる別のissueのエントリがあれば拒否する(t *testing.T) {
	// Arrange
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "feature 109", Template: "feat", Modify: []string{"a.go"}})

	// Act
	_, err := ports.enqueueUseCase().Execute(context.Background(), ports.declare(queueInput{Issue: "feature-109", Template: "feat", Create: []string{"z.go"}}))

	// Assert
	if err == nil || !strings.Contains(err.Error(), `cell name "feature-109"`) {
		t.Fatalf("error = %v, want the cell name error", err)
	}
	if got := ports.queuedIssues(); !reflect.DeepEqual(got, []string{"feature 109"}) {
		t.Fatalf("queue = %#v", got)
	}
}

func TestMarkCellMergedとAbandonedはエントリを消すだけで次はSyncがSequence順に開始する(t *testing.T) {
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
			if got := ports.queuedIssues(); !reflect.DeepEqual(got, []string{"2", "3", "4"}) {
				t.Fatalf("queue = %#v", got)
			}
			// Merged and abandon neither fork nor clean; Cell 1 stays.
			if got := ports.startedIssues(); !reflect.DeepEqual(got, []string{"1"}) {
				t.Fatalf("%s forked or cleaned: %#v", mark, got)
			}
			synced := ports.sync(t)
			// Sync cleans the merged Cell 1 and keeps the abandoned one.
			// 4 still waits for 3, which started just now.
			want, cleaned := []string{"1", "2", "3"}, []string(nil)
			if mark == "merged" {
				want, cleaned = []string{"2", "3"}, []string{"1"}
			}
			if got := ports.startedIssues(); !reflect.DeepEqual(got, want) {
				t.Fatalf("cells = %#v", got)
			}
			if !reflect.DeepEqual(synced.Cleaned, cleaned) {
				t.Fatalf("cleaned = %#v", synced.Cleaned)
			}
			if len(synced.Started) != 2 || synced.Started[0].Issue != "2" || synced.Started[1].Issue != "3" {
				t.Fatalf("started = %#v", synced.Started)
			}
		})
	}
}

func TestMarkCellMergedはForkで作ったCellでも動きを変えない(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-x", "9", "feat"})
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	if _, err := (MarkCellMergedUseCase{Cells: ports}).Execute(context.Background(), MarkCellMergedInput{Cell: "9"}); err != nil {
		t.Fatal(err)
	}
	if got := ports.queuedIssues(); !reflect.DeepEqual(got, []string{"1"}) {
		t.Fatalf("queue = %#v", got)
	}
}

func TestDequeueCellは待ちのエントリを消すだけで実行中はエラーにする(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.sync(t)
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "3", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "4", Template: "feat", Create: []string{"d.go"}})
	dequeue := DequeueCellUseCase{Cells: ports}
	if _, err := dequeue.Execute(context.Background(), DequeueCellInput{Issue: "1"}); err == nil || !strings.Contains(err.Error(), "paracell merged") {
		t.Fatalf("running entry: error = %v", err)
	}
	if _, err := dequeue.Execute(context.Background(), DequeueCellInput{Issue: "missing"}); err == nil {
		t.Fatal("missing entry removed")
	}
	removed, err := dequeue.Execute(context.Background(), DequeueCellInput{Issue: "2"})
	if err != nil || removed.Issue != "2" {
		t.Fatalf("removed = %#v, err = %v", removed, err)
	}
	if got := ports.queuedIssues(); !reflect.DeepEqual(got, []string{"1", "3", "4"}) {
		t.Fatalf("queue = %#v", got)
	}
	// 4 does not wait for anyone, but only sync starts it.
	if got := ports.startedIssues(); !reflect.DeepEqual(got, []string{"1"}) {
		t.Fatalf("dequeue forked: %#v", got)
	}
}

func TestSyncはForkが失敗したエントリを報告しCellGroupがあれば実行中として残す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.enqueue(t, queueInput{Issue: "2", Template: "feat", Create: []string{"b.go"}})
	ports.createSourceErr = errors.New("create source")
	output, err := (SyncCellsUseCase{Config: ports, Cells: ports, Clean: ports.clean(), Fork: ports.fork()}).Execute(context.Background())
	if !errors.Is(err, ports.createSourceErr) {
		t.Fatalf("error = %v", err)
	}
	if len(output.Failed) != 2 || output.Failed[0].Entry.Issue != "1" || output.Failed[1].Entry.Issue != "2" || len(output.Started) != 0 {
		t.Fatalf("output = %#v", output)
	}
	group, ok := ports.groupForIssue("1")
	if !ok || group.Creation.Status != cell.CreationFailed || group.QueueEntryID == "" {
		t.Fatalf("group = %#v", group)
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

func TestSyncは開始前に失敗したエントリを次の実行でやり直す(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	ports.configErr = errors.New("config is broken")
	output, err := (SyncCellsUseCase{Config: ports, Cells: ports, Clean: ports.clean(), Fork: ports.fork()}).Execute(context.Background())
	if !errors.Is(err, ports.configErr) || len(output.Failed) != 1 {
		t.Fatalf("output = %#v, err = %v", output, err)
	}
	if _, ok := ports.groupForIssue("1"); ok {
		t.Fatal("a fork failing before the CellGroup created one")
	}
	ports.configErr = nil
	if synced := ports.sync(t); len(synced.Started) != 1 || synced.Started[0].Issue != "1" {
		t.Fatalf("output = %#v", synced)
	}
	if synced := ports.sync(t); len(synced.Started) != 0 {
		t.Fatalf("second sync started again: %#v", synced)
	}
}

func TestForkCellはキューの判定に入らない(t *testing.T) {
	ports := newQueueTestPorts("a.go")
	ports.enqueue(t, queueInput{Issue: "1", Template: "feat", Modify: []string{"a.go"}})
	forked, err := ports.fork().Execute(context.Background(), ForkCellInput{Issue: "2", Template: "feat"})
	if err != nil {
		t.Fatal(err)
	}
	if group := ports.groupOf(t, forked); group.QueueEntryID != "" {
		t.Fatalf("fork set QueueEntryID: %#v", group)
	}
	if got := ports.queuedIssues(); !reflect.DeepEqual(got, []string{"1"}) {
		t.Fatalf("fork changed the queue: %#v", got)
	}
}

// The declaration comes from the port, not from the input.
func TestEnqueueCellは宣言ファイルのパスで照合して登録する(t *testing.T) {
	// Arrange
	ports := newQueueTestPorts("a.go")
	ports.plans["1"] = ChangePlanDeclaration{Source: ".paracell/plans/1.paths", Modify: []string{"a.go"}, Create: []string{"b.go"}}

	// Act
	output, err := ports.enqueueUseCase().Execute(context.Background(), EnqueueCellInput{Issue: "1", Template: "feat"})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	var modify, create []string
	for _, path := range output.Entry.Plan.Modify {
		modify = append(modify, path.Value)
	}
	for _, path := range output.Entry.Plan.Create {
		create = append(create, path.Value)
	}
	if !reflect.DeepEqual(modify, []string{"a.go"}) || !reflect.DeepEqual(create, []string{"b.go"}) {
		t.Fatalf("plan = %#v", output.Entry.Plan)
	}
}

// A declaration the port cannot read registers nothing.
func TestEnqueueCellは宣言を読めなければエラーにし何も登録しない(t *testing.T) {
	// Arrange
	ports := newQueueTestPorts("a.go")

	// Act
	_, err := ports.enqueueUseCase().Execute(context.Background(), EnqueueCellInput{Issue: "1", Template: "feat"})

	// Assert
	if !errors.Is(err, errMissingPlan) {
		t.Fatalf("error = %v, want the port error", err)
	}
	if len(ports.cells.Queue.Entries) != 0 || len(ports.cells.Groups) != 0 {
		t.Fatalf("state changed: %#v", ports.cells)
	}
}

// A declaration without any path or with an invalid path names the file.
func TestEnqueueCellは宣言の誤りを宣言ファイルのパスつきで拒否する(t *testing.T) {
	cases := map[string]ChangePlanDeclaration{
		"empty":    {Source: ".paracell/plans/1.paths"},
		"absolute": {Source: ".paracell/plans/1.paths", Modify: []string{"/a.go"}},
	}
	for name, declaration := range cases {
		t.Run(name, func(t *testing.T) {
			// Arrange
			ports := newQueueTestPorts("a.go")
			ports.plans["1"] = declaration

			// Act
			_, err := ports.enqueueUseCase().Execute(context.Background(), EnqueueCellInput{Issue: "1", Template: "feat"})

			// Assert
			if err == nil || !strings.HasPrefix(err.Error(), ".paracell/plans/1.paths: ") {
				t.Fatalf("error = %v", err)
			}
			if len(ports.cells.Queue.Entries) != 0 {
				t.Fatalf("state changed: %#v", ports.cells)
			}
		})
	}
}
