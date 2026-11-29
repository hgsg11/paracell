package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/adapter/state"
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/usecase"
)

// The paths come only from the declaration file.
func TestQueueコマンドはfork系のオプションだけを解析しmodifyとcreateを受け付けない(t *testing.T) {
	cmd, err := ParseCommand([]string{"queue", "173", "--template", "feat", "--note", "n", "--prefix", "fix", "--command", "run"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Kind != CommandQueue || cmd.Issue != "173" || cmd.Template != "feat" || cmd.Prefix != "fix" || cmd.Command != "run" || cmd.Note == nil || *cmd.Note != "n" {
		t.Fatalf("cmd = %#v", cmd)
	}
	for _, args := range [][]string{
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

func TestPlannedとDequeueとSyncコマンドを解析できる(t *testing.T) {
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
	sync, err := ParseCommand([]string{"sync"})
	if err != nil || sync.Kind != CommandSync {
		t.Fatalf("sync = %#v, %v", sync, err)
	}
	for _, args := range [][]string{{"planned", "a", "b"}, {"dequeue"}, {"dequeue", ""}, {"dequeue", "1", "2"}, {"sync", "now"}} {
		if _, err := ParseCommand(args); err == nil {
			t.Fatalf("ParseCommand(%v) accepted", args)
		}
	}
}

// TestRunはQueueで待ちを作りPlannedとLsで見せDequeueで消す runs the queue
// commands, none of which forks: the first entry is already running as a Cell.
func TestRunはQueueで待ちを作りPlannedとLsで見せDequeueで消す(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	dir := t.TempDir()
	config := []byte("project:\n  name: myapp\nproviders:\n  source: git\n  workspace: tmux\ntemplates:\n  default:\n    commanderCell:\n      name: workspace\n      workspace:\n        windows: []\n")
	if err := os.WriteFile(filepath.Join(dir, "paracell.yaml"), config, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	writePlan := func(issue string, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, ".paracell", "plans"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".paracell", "plans", issue+".paths"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store := state.SQLiteCellAdapter{Path: filepath.Join(dir, ".paracell", "state.db")}
	running := appTestCell("cell-1", "1", "default")
	running.Group.QueueEntryID = "e1"
	if err := store.UpdateCells(context.Background(), func(set usecase.CellSet) (usecase.CellSet, error) {
		path, _ := queue.NewWorkspacePath("a.go")
		plan, _ := queue.NewChangePlan([]queue.WorkspacePath{path}, nil)
		if _, err := set.Queue.Enqueue("e1", "1", cell.CellNameOf, plan, queue.ForkRequest{Template: "default"}, queue.NewExistingPaths([]queue.WorkspacePath{path})); err != nil {
			return set, err
		}
		set.Groups = append(set.Groups, running.Group)
		set.Commanders = append(set.Commanders, running.Commander)
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}

	// The declaration file is read, comments and blank lines
	// are skipped, and the file stays after the queue.
	writePlan("2", "# #2\n\nmodify a.go\ncreate  b.go\n")
	output, err := captureStdout(func() error {
		return Run(context.Background(), []string{"queue", "2", "--template", "default", "--note", "second"}, dir)
	})
	if err != nil || output != "waiting 2 for 1\n" {
		t.Fatalf("queue output = %q, err = %v", output, err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".paracell", "plans", "2.paths")); err != nil {
		t.Fatalf("declaration file removed: %v", err)
	}
	writePlan("4", "create c.go\n")
	output, err = captureStdout(func() error {
		return Run(context.Background(), []string{"queue", "4", "--template", "default"}, dir)
	})
	if err != nil || output != "ready 4 (paracell sync starts it)\n" {
		t.Fatalf("queue ready output = %q, err = %v", output, err)
	}
	if err := Run(context.Background(), []string{"dequeue", "4"}, dir); err != nil {
		t.Fatal(err)
	}
	writePlan("3", "modify missing.go\ncreate a.go\n")
	if _, err := captureStdout(func() error {
		return Run(context.Background(), []string{"queue", "3", "--template", "default"}, dir)
	}); err == nil || !strings.Contains(err.Error(), `modify "missing.go"`) || !strings.Contains(err.Error(), `create "a.go"`) {
		t.Fatalf("invalid queue error = %v", err)
	}
	// Without the declaration file, the error tells where to write and how.
	if _, err := captureStdout(func() error {
		return Run(context.Background(), []string{"queue", "5", "--template", "default"}, dir)
	}); err == nil || !strings.Contains(err.Error(), ".paracell/plans/5.paths") || !strings.Contains(err.Error(), "modify ") {
		t.Fatalf("missing declaration error = %v", err)
	}
	// A malformed line names the file and line, and nothing is queued.
	writePlan("6", "modify d.go\nedit e.go\n")
	if _, err := captureStdout(func() error {
		return Run(context.Background(), []string{"queue", "6", "--template", "default"}, dir)
	}); err == nil || !strings.Contains(err.Error(), ".paracell/plans/6.paths:2:") {
		t.Fatalf("malformed declaration error = %v", err)
	}
	// A file without any declaration is rejected with its path, and nothing is queued.
	writePlan("7", "# nothing yet\n")
	if _, err := captureStdout(func() error {
		return Run(context.Background(), []string{"queue", "7", "--template", "default"}, dir)
	}); err == nil || !strings.Contains(err.Error(), ".paracell/plans/7.paths") {
		t.Fatalf("empty declaration error = %v", err)
	}

	output, err = captureStdout(func() error { return Run(context.Background(), []string{"planned", "b"}, dir) })
	if err != nil || output != "KIND\tPATH\tISSUE\tNOTE\ncreate\tb.go\t2\tsecond\n" {
		t.Fatalf("planned output = %q, err = %v", output, err)
	}
	output, err = captureStdout(func() error { return Run(context.Background(), []string{"ls"}, dir) })
	if err != nil || !strings.HasSuffix(output, "\nWAITING\tNOTE\tBLOCKED_BY\n2\tsecond\t1\n") {
		t.Fatalf("ls output = %q, err = %v", output, err)
	}

	if err := Run(context.Background(), []string{"dequeue", "1"}, dir); err == nil || !strings.Contains(err.Error(), "paracell merged") {
		t.Fatalf("dequeue running error = %v", err)
	}
	if err := Run(context.Background(), []string{"dequeue", "2"}, dir); err != nil {
		t.Fatal(err)
	}
	set, err := store.LoadCells(context.Background())
	if err != nil || len(set.Queue.Entries) != 1 || set.Queue.Entries[0].Issue != "1" || len(set.Groups) != 1 {
		t.Fatalf("queue = %#v, groups = %#v, %v", set.Queue, set.Groups, err)
	}

	// Only 1 is left and it is running, so sync has nothing to do.
	output, err = captureStdout(func() error { return Run(context.Background(), []string{"sync"}, dir) })
	if err != nil || output != "nothing to sync\n" {
		t.Fatalf("sync output = %q, err = %v", output, err)
	}
}
