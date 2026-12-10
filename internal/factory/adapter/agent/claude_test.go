package agent

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/factory/adapter/command"
	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"github.com/hgsg11/paracell/internal/factory/port"
)

type recordingRunner struct {
	err      error
	commands []command.Command
}

func (r *recordingRunner) Output(_ context.Context, cmd command.Command) (string, error) {
	r.commands = append(r.commands, cmd)
	return "", r.err
}

func TestQueueTicket_AC3_プロジェクトルートでPARACELL_CELLを外してclaudeを動かす(t *testing.T) {
	runner := &recordingRunner{}

	err := ClaudeAdapter{Runner: runner, Root: "/project"}.QueueTicket(context.Background(), "12")

	if err != nil {
		t.Fatal(err)
	}
	cmd := runner.commands[0]
	if cmd.Dir != "/project" || cmd.Name != "claude" || cmd.Args[0] != "-p" || !strings.Contains(cmd.Args[1], "paracell-queue") || !slices.Equal(cmd.UnsetEnv, []string{"PARACELL_CELL"}) {
		t.Fatalf("command = %+v", cmd)
	}
	if cmd.Args[2] != "--allowedTools" || !strings.Contains(cmd.Args[3], "Write(//project/.paracell/plans/**)") || !strings.Contains(cmd.Args[3], "Bash(paracell queue:*)") || !strings.Contains(cmd.Args[3], "Bash(gh issue view:*)") {
		t.Fatalf("allowed tools = %v", cmd.Args[2:])
	}
}

func TestImplement_AC3_セッションIDとモデルを渡してworktreeで動かす(t *testing.T) {
	runner := &recordingRunner{}

	err := ClaudeAdapter{Runner: runner}.Implement(context.Background(), port.ImplementRequest{Workdir: "/cells/12", Issue: "12", Model: "opus", SessionID: "s-1"})

	if err != nil {
		t.Fatal(err)
	}
	cmd := runner.commands[0]
	if cmd.Dir != "/cells/12" || !slices.Equal(cmd.Args[2:], []string{"--session-id", "s-1", "--model", "opus"}) {
		t.Fatalf("command = %+v", cmd)
	}
}

func TestResume_AC3_指示とフィードバックを足してresumeする(t *testing.T) {
	runner := &recordingRunner{}

	err := ClaudeAdapter{Runner: runner}.Resume(context.Background(), port.ResumeRequest{
		Workdir: "/cells/12", Issue: "12", Model: "opus", SessionID: "s-1",
		Instructions: []string{"use the helper"}, Feedback: []ticket.Feedback{{ID: "c1", Author: "owner", Body: "rename it"}},
	})

	if err != nil {
		t.Fatal(err)
	}
	cmd := runner.commands[0]
	if cmd.Dir != "/cells/12" || !slices.Equal(cmd.Args[2:], []string{"--resume", "s-1", "--model", "opus"}) || !strings.Contains(cmd.Args[1], "use the helper") || !strings.Contains(cmd.Args[1], "owner: rename it") {
		t.Fatalf("command = %+v", cmd)
	}
}

func TestImplement_AC3_モデルが空ならmodelを付けない(t *testing.T) {
	runner := &recordingRunner{}

	err := ClaudeAdapter{Runner: runner}.Implement(context.Background(), port.ImplementRequest{Workdir: "/cells/12", Issue: "12", SessionID: "s-1"})

	if err != nil {
		t.Fatal(err)
	}
	if got := runner.commands[0].Args[2:]; !slices.Equal(got, []string{"--session-id", "s-1"}) {
		t.Fatalf("args = %v, want no --model", got)
	}
}

func TestClaudeAdapter_AC3_claudeの失敗をissue付きで返す(t *testing.T) {
	failure := errors.New("claude exited with status 1")
	adapter := ClaudeAdapter{Runner: &recordingRunner{err: failure}, Root: "/project"}
	calls := map[string]func() error{
		"QueueTicket": func() error { return adapter.QueueTicket(context.Background(), "12") },
		"Implement":   func() error { return adapter.Implement(context.Background(), port.ImplementRequest{Issue: "12"}) },
		"Resume":      func() error { return adapter.Resume(context.Background(), port.ResumeRequest{Issue: "12"}) },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := call()

			if !errors.Is(err, failure) || !strings.Contains(err.Error(), "issue 12") {
				t.Fatalf("%s error = %v, want the runner error with the issue", name, err)
			}
		})
	}
}
