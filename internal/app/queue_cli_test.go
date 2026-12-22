package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/adapter/provider"
	"github.com/hgsg11/paracell/internal/engine/adapter/state"
	"github.com/hgsg11/paracell/internal/engine/domain/template"
	"github.com/hgsg11/paracell/internal/engine/usecase"
)

func TestQueueコマンドはタイトルを必須にしfork系のオプションだけを解析する(t *testing.T) {
	cmd, err := ParseCommand([]string{"queue", "173", "--template", "feat", "--title", "開発チケット", "--prefix", "fix", "--command", "run"})

	if err != nil {
		t.Fatal(err)
	}
	if cmd.Kind != CommandQueue || cmd.Issue != "173" || cmd.Template != "feat" || cmd.Prefix != "fix" || cmd.Command != "run" || cmd.Title == nil || *cmd.Title != "開発チケット" {
		t.Fatalf("cmd = %#v", cmd)
	}
	for _, args := range [][]string{
		{"queue", "173", "--template", "feat"},
		{"queue", "173", "--template", "feat", "--title", "t", "--note", "n"},
		{"queue", "173", "--template", "feat", "--title", "t", "--title", "u"},
		{"queue", "173", "--title", "t"},
		{"queue", "173", "--template", "feat", "--modify", "a.go"},
		{"queue", "173", "--template", "feat", "--create", "b.go"},
		{"queue", "173", "--modify", "a.go"},
		{"queue", "173", "--template"},
		{"queue", "173", "--template", "feat", "--template", "fix"},
		{"queue", "173", "--template", "feat", "--unknown", "x"},
		{"queue", "", "--template", "feat"},
	} {
		if _, err := ParseCommand(args); err == nil {
			t.Fatalf("ParseCommand(%v) accepted", args)
		}
	}
}

func TestPlannedとDequeueとStartコマンドを解析でき_AC3_AC4_startはheadlessを指定したときだけHeadlessにする(t *testing.T) {
	planned, err := ParseCommand([]string{"planned"})
	if err != nil || planned.Kind != CommandPlanned || planned.PathPrefix != "" {
		t.Fatalf("planned = %#v, %v", planned, err)
	}
	prefixed, err := ParseCommand([]string{"planned", "internal/"})
	if err != nil || prefixed.PathPrefix != "internal/" {
		t.Fatalf("prefixed = %#v, %v", prefixed, err)
	}
	dequeue, err := ParseCommand([]string{"dequeue", "173"})
	if err != nil || dequeue.Kind != CommandDequeue || dequeue.Issue != "173" {
		t.Fatalf("dequeue = %#v, %v", dequeue, err)
	}
	start, err := ParseCommand([]string{"start", "174"})
	if err != nil || !reflect.DeepEqual(start, Command{Kind: CommandStart, Issue: "174"}) {
		t.Fatalf("start = %#v, %v", start, err)
	}
	headless, err := ParseCommand([]string{"start", "174", "--headless"})
	if err != nil || !reflect.DeepEqual(headless, Command{Kind: CommandStart, Issue: "174", Headless: true}) {
		t.Fatalf("headless = %#v, %v", headless, err)
	}
	for _, args := range [][]string{{"planned", "a", "b"}, {"dequeue"}, {"dequeue", ""}, {"dequeue", "1", "2"}, {"start"}, {"start", ""}, {"start", "1", "2"}, {"start", "1", "--force"}, {"start", "1", "--headless", "--headless"}, {"sync"}} {
		if _, err := ParseCommand(args); err == nil {
			t.Fatalf("ParseCommand(%v) accepted", args)
		}
	}
}

type queueCLIProject struct {
	dir   string
	store state.SQLiteCellAdapter
}

func newQueueCLIProject(t *testing.T) queueCLIProject {
	t.Helper()
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	config := []byte("project:\n  name: myapp\nproviders:\n  source: git\n  workspace: tmux\ntemplates:\n  default:\n    commanderCell:\n      name: workspace\n      workspace:\n        windows: []\n")
	if err := os.WriteFile(filepath.Join(dir, "paracell.yaml"), config, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".paracell", "plans"), 0o755); err != nil {
		t.Fatal(err)
	}
	return queueCLIProject{dir: dir, store: state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}}
}

func (p queueCLIProject) queue(t *testing.T, issue string, title string, declaration string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(p.dir, ".paracell", "plans", issue+".paths"), []byte(declaration), 0o644); err != nil {
		t.Fatal(err)
	}
	return p.run(t, "queue", issue, "--template", "default", "--title", title)
}

func (p queueCLIProject) run(t *testing.T, args ...string) string {
	t.Helper()
	output, err := captureStdout(func() error {
		_, err := run(context.Background(), args, p.dir)
		return err
	})
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return output
}

func (p queueCLIProject) loadCells(t *testing.T) usecase.CellSet {
	t.Helper()
	cells, err := p.store.LoadCells(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return cells
}

func (p queueCLIProject) startFirstTicket(t *testing.T) {
	t.Helper()
	if err := p.store.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
		running := appTicketCell("cell-1", "1", "default", set.Tickets[0].ID)
		set.QueueEntries = nil
		set.Groups = append(set.Groups, running.Group)
		set.Commanders = append(set.Commanders, running.Commander)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRunはQueueで待ちを作りPlannedとLsでタイトルと待つ相手を見せる(t *testing.T) {
	project := newQueueCLIProject(t)
	readyOutput := project.queue(t, "1", "first", "modify a.go\n")
	project.startFirstTicket(t)

	waitingOutput := project.queue(t, "2", "second", "# #2\n\nmodify a.go\ncreate  b.go\n")
	planned, plannedErr := captureStdout(func() error { _, err := run(context.Background(), []string{"planned", "b"}, project.dir); return err })
	list, listErr := captureStdout(func() error { _, err := run(context.Background(), []string{"ls"}, project.dir); return err })

	if readyOutput != "ready 1 (paracell start 1 starts it)\n" || waitingOutput != "waiting 2 for 1\n" {
		t.Fatalf("queue outputs = %q, %q", readyOutput, waitingOutput)
	}
	if _, err := os.Stat(filepath.Join(project.dir, ".paracell", "plans", "2.paths")); err != nil {
		t.Fatalf("declaration file removed: %v", err)
	}
	if plannedErr != nil || planned != "KIND\tPATH\tISSUE\tTITLE\ncreate\tb.go\t2\tsecond\n" {
		t.Fatalf("planned output = %q, err = %v", planned, plannedErr)
	}
	if listErr != nil || !strings.Contains(list, "\nfirst\tdefault\t") || !strings.HasSuffix(list, "\nWAITING\tTITLE\tBLOCKED_BY\n2\tsecond\t1\n") {
		t.Fatalf("ls output = %q, err = %v", list, listErr)
	}
}

func TestRunはDequeueで開始前のチケットを消し開始済みのチケットは拒否する(t *testing.T) {
	project := newQueueCLIProject(t)
	project.queue(t, "1", "first", "modify a.go\n")
	project.startFirstTicket(t)
	project.queue(t, "2", "second", "modify a.go\ncreate b.go\n")

	_, runningErr := run(context.Background(), []string{"dequeue", "1"}, project.dir)
	_, waitingErr := run(context.Background(), []string{"dequeue", "2"}, project.dir)
	startOutput, startErr := captureStdout(func() error { _, err := run(context.Background(), []string{"start", "1"}, project.dir); return err })

	if runningErr == nil || !strings.Contains(runningErr.Error(), "paracell done") {
		t.Fatalf("dequeue running error = %v", runningErr)
	}
	if waitingErr != nil {
		t.Fatal(waitingErr)
	}
	set, err := project.store.LoadCells(context.Background())
	if err != nil || len(set.QueueEntries) != 0 || len(set.Plans.Items) != 1 || len(set.Groups) != 1 || len(set.Tickets) != 1 || set.Tickets[0].Issue != "1" {
		t.Fatalf("set = %#v, %v", set, err)
	}
	if startErr != nil || startOutput != "already started 1\n" {
		t.Fatalf("start output = %q, err = %v", startOutput, startErr)
	}
}

func TestRunはDequeue_AC4_で依存している後続があれば拒否しissueを表示する(t *testing.T) {
	project := newQueueCLIProject(t)
	project.queue(t, "1", "t1", "create new.go\n")
	project.queue(t, "2", "t2", "modify new.go\n")

	_, err := run(context.Background(), []string{"dequeue", "1"}, project.dir)

	if err == nil || !strings.Contains(err.Error(), "issues 2") {
		t.Fatalf("error = %v", err)
	}
	set, err := project.store.LoadCells(context.Background())
	if err != nil || len(set.Plans.Items) != 2 || len(set.QueueEntries) != 2 || len(set.Tickets) != 2 {
		t.Fatalf("plans = %#v, entries = %#v, tickets = %#v, %v", set.Plans, set.QueueEntries, set.Tickets, err)
	}
}

func TestRunはAbandon_AC4_で依存している後続があれば拒否しissueを表示する(t *testing.T) {
	project := newQueueCLIProject(t)
	project.queue(t, "1", "t1", "create new.go\n")
	project.startFirstTicket(t)
	project.queue(t, "2", "t2", "modify new.go\n")

	_, err := run(context.Background(), []string{"abandon", "1"}, project.dir)

	if err == nil || !strings.Contains(err.Error(), "issues 2") {
		t.Fatalf("error = %v", err)
	}
	set, err := project.store.LoadCells(context.Background())
	if err != nil || len(set.Plans.Items) != 2 || len(set.Tickets) != 2 || len(set.Groups) != 1 {
		t.Fatalf("set = %#v, %v", set, err)
	}
}

func TestRunはDone_AC2_でCellとチケットとPlanを消し待っていたチケットをStartで開始する(t *testing.T) {
	project := newQueueCLIProject(t)
	useSucceedingCommands(t, "tmux", "git")
	project.queue(t, "1", "first", "modify a.go\n")
	project.startFirstTicket(t)
	project.queue(t, "2", "second", "modify a.go\n")

	_, doneErr := run(context.Background(), []string{"done", "1"}, project.dir)
	startOutput, startErr := captureStdout(func() error { _, err := run(context.Background(), []string{"start", "2"}, project.dir); return err })

	if doneErr != nil || startErr != nil || startOutput != "started 2\n" {
		t.Fatalf("done = %v, start = %q, %v", doneErr, startOutput, startErr)
	}
	set, err := project.store.LoadCells(context.Background())
	if err != nil || len(set.Tickets) != 1 || set.Tickets[0].Issue != "2" || len(set.Plans.Items) != 1 || len(set.Groups) != 1 || set.Groups[0].Issue() != "2" {
		t.Fatalf("set = %#v, %v", set, err)
	}
}

func TestRun_AC2_AC3_tmuxがなくても同じqueueとheadlessのstartを2回呼べてlsとdoneとabandonとcleanが動く(t *testing.T) {
	project := newQueueCLIProject(t)
	useSucceedingCommands(t)

	project.queue(t, "1", "title of 1", "modify a.go\n")
	project.queue(t, "2", "title of 2", "create b.go\n")
	queued := project.loadCells(t)
	project.queue(t, "1", "title of 1", "modify a.go\n")
	project.queue(t, "2", "title of 2", "create b.go\n")
	requeued := project.loadCells(t)
	project.run(t, "start", "1", "--headless")
	project.run(t, "start", "2", "--headless")
	started := project.loadCells(t)
	project.run(t, "start", "1", "--headless")
	project.run(t, "start", "2", "--headless")
	restarted := project.loadCells(t)
	list := project.run(t, "ls")
	_, enterErr := runEnterCmd(context.Background(), usecase.EnterCellUseCase{Cells: project.store, WorkspaceFactory: provider.Factory{}}, "1")
	project.run(t, "abandon", "2")
	project.run(t, "clean", "2")
	project.run(t, "done", "1")
	finished := project.loadCells(t)

	if len(queued.Tickets) != 2 || len(queued.Plans.Items) != 2 || len(queued.QueueEntries) != 2 {
		t.Fatalf("queued = %#v", queued)
	}
	if !reflect.DeepEqual(requeued, queued) {
		t.Fatalf("second queue changed the state: %#v", requeued)
	}
	if !reflect.DeepEqual(restarted, started) {
		t.Fatalf("second start changed the state: %#v", restarted)
	}
	if len(started.Groups) != 2 || len(started.Commanders) != 2 || started.Commanders[0].Workspace().Driver() != string(template.Headless) || started.Commanders[1].Workspace().Driver() != string(template.Headless) {
		t.Fatalf("started = %#v", started)
	}
	if !reflect.DeepEqual(started.Tickets, queued.Tickets) || !reflect.DeepEqual(started.Plans, queued.Plans) {
		t.Fatalf("start changed tickets or plans: %#v", started)
	}
	if !strings.Contains(list, "title of 1\tdefault\tready\tready\t-\t-\n") || !strings.Contains(list, "title of 2\tdefault\tready\tready\t-\t-\n") {
		t.Fatalf("ls = %q", list)
	}
	if enterErr == nil || !strings.Contains(enterErr.Error(), "cell 1 has no workspace because its workspace driver is headless") {
		t.Fatalf("enter error = %v", enterErr)
	}
	if len(finished.Groups)+len(finished.Commanders)+len(finished.Tickets)+len(finished.Plans.Items)+len(finished.QueueEntries) != 0 {
		t.Fatalf("finished = %#v", finished)
	}
}
