package claude

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/factory/internal/adapter/command"
	"github.com/hgsg11/paracell/factory/internal/domain/port"
)

type recordingRunner struct {
	output   string
	err      error
	commands []command.Command
}

func (r *recordingRunner) Output(_ context.Context, cmd command.Command) (string, error) {
	r.commands = append(r.commands, cmd)
	return r.output, r.err
}

func TestQueueTicket_AC1_プロジェクトルートでPARACELL_CELLを外してclaudeを動かす(t *testing.T) {
	runner := &recordingRunner{output: "queued 12\nRESULT: queued\n"}

	_, err := Adapter{Runner: runner, Root: "/project"}.QueueTicket(context.Background(), "12")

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

func TestImplement_AC1_セッションIDとモデルを渡してworktreeで動かす(t *testing.T) {
	runner := &recordingRunner{}

	err := Adapter{Runner: runner}.Implement(context.Background(), port.ImplementRequest{Workdir: "/cells/12", Issue: "12", Model: "opus", SessionID: "s-1"})

	if err != nil {
		t.Fatal(err)
	}
	cmd := runner.commands[0]
	if cmd.Dir != "/cells/12" || !slices.Equal(cmd.Args[2:], []string{"--session-id", "s-1", "--model", "opus"}) {
		t.Fatalf("command = %+v", cmd)
	}
}

func TestImplement_AC1_activityのリトライでは同じセッションをresumeする(t *testing.T) {
	runner := &recordingRunner{}

	err := Adapter{Runner: runner}.Implement(context.Background(), port.ImplementRequest{Workdir: "/cells/12", Issue: "12", SessionID: "s-1", Attempt: 2})

	if err != nil {
		t.Fatal(err)
	}
	cmd := runner.commands[0]
	if !slices.Equal(cmd.Args[2:], []string{"--resume", "s-1"}) || !strings.Contains(cmd.Args[1], "development ticket 12") {
		t.Fatalf("command = %+v", cmd)
	}
}

func TestResume_AC1_指示を足してresumeする(t *testing.T) {
	runner := &recordingRunner{}

	err := Adapter{Runner: runner}.Resume(context.Background(), port.ResumeRequest{
		Workdir: "/cells/12", Issue: "12", Model: "opus", SessionID: "s-1",
		Instructions: []string{"use the helper"},
	})

	if err != nil {
		t.Fatal(err)
	}
	cmd := runner.commands[0]
	if cmd.Dir != "/cells/12" || !slices.Equal(cmd.Args[2:], []string{"--resume", "s-1", "--model", "opus"}) || !strings.Contains(cmd.Args[1], "use the helper") || !strings.Contains(cmd.Args[1], "verify, commit, and push to the pull request") {
		t.Fatalf("command = %+v", cmd)
	}
}

func TestAdapter_AC1_ImplementとResumeのプロンプトにマーカーもフィードバックの節もない(t *testing.T) {
	runner := &recordingRunner{}
	adapter := Adapter{Runner: runner}

	implementErr := adapter.Implement(context.Background(), port.ImplementRequest{Workdir: "/cells/12", Issue: "12", SessionID: "s-1"})
	resumeErr := adapter.Resume(context.Background(), port.ResumeRequest{Workdir: "/cells/12", Issue: "12", SessionID: "s-1", Instructions: []string{"use the helper"}})

	if implementErr != nil || resumeErr != nil {
		t.Fatalf("Implement = %v, Resume = %v", implementErr, resumeErr)
	}
	if len(runner.commands) != 2 {
		t.Fatalf("commands = %d, want Implement and Resume", len(runner.commands))
	}
	for _, cmd := range runner.commands {
		prompt := cmd.Args[1]
		if strings.Contains(prompt, "<!--") || strings.Contains(prompt, "Start every comment") || strings.Contains(prompt, "feedback on your pull request") {
			t.Errorf("prompt carries a marker or feedback section:\n%s", prompt)
		}
	}
}

func TestImplement_AC1_モデルが空ならmodelを付けない(t *testing.T) {
	runner := &recordingRunner{}

	err := Adapter{Runner: runner}.Implement(context.Background(), port.ImplementRequest{Workdir: "/cells/12", Issue: "12", SessionID: "s-1"})

	if err != nil {
		t.Fatal(err)
	}
	if got := runner.commands[0].Args[2:]; !slices.Equal(got, []string{"--session-id", "s-1"}) {
		t.Fatalf("args = %v, want no --model", got)
	}
}

func TestAdapter_AC1_claudeの失敗をissue付きで返す(t *testing.T) {
	failure := errors.New("claude exited with status 1")
	adapter := Adapter{Runner: &recordingRunner{err: failure}, Root: "/project"}
	calls := map[string]func() error{
		"QueueTicket": func() error {
			_, err := adapter.QueueTicket(context.Background(), "12")
			return err
		},
		"Implement": func() error { return adapter.Implement(context.Background(), port.ImplementRequest{Issue: "12"}) },
		"Resume":    func() error { return adapter.Resume(context.Background(), port.ResumeRequest{Issue: "12"}) },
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

func TestQueueTicket_AC1_最後のRESULT行を結果としそれより前を理由として返す(t *testing.T) {
	cases := map[string]struct {
		output string
		want   port.QueueReport
	}{
		"登録した":      {"queued 12\nRESULT: queued\n", port.QueueReport{Result: port.QueueResultQueued, Message: "queued 12"}},
		"中身で拒否した":   {"no target names internal/x\nname the files to change\n\nRESULT: rejected\n\n", port.QueueReport{Result: port.QueueResultRejected, Message: "no target names internal/x\nname the files to change"}},
		"前提を待つ":     {"needs ticket 40 queued first\nRESULT: deferred", port.QueueReport{Result: port.QueueResultDeferred, Message: "needs ticket 40 queued first"}},
		"RESULT行だけ": {"RESULT: rejected", port.QueueReport{Result: port.QueueResultRejected}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			runner := &recordingRunner{output: tc.output}

			report, err := Adapter{Runner: runner, Root: "/project"}.QueueTicket(context.Background(), "12")

			if err != nil || report != tc.want {
				t.Fatalf("QueueTicket = %+v, %v; want %+v", report, err, tc.want)
			}
		})
	}
}

func TestQueueTicket_AC1_RESULT行がないか未知の結果ならエラーにする(t *testing.T) {
	for _, output := range []string{"", "queued 12", "RESULT: queued\nlater text", "RESULT: maybe"} {
		runner := &recordingRunner{output: output}

		_, err := Adapter{Runner: runner, Root: "/project"}.QueueTicket(context.Background(), "12")

		if err == nil || !strings.Contains(err.Error(), "issue 12") {
			t.Errorf("QueueTicket with output %q = %v, want an error", output, err)
		}
	}
}
