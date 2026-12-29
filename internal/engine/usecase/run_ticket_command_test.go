package usecase

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

type recordingCellCommands struct {
	exitCode int
	started  bool
	err      error
	runs     int
	resource cell.WorkspaceResource
	command  []string
}

func (r *recordingCellCommands) RunInCell(_ context.Context, resource cell.WorkspaceResource, command []string) (int, bool, error) {
	r.runs++
	r.resource = resource
	r.command = append([]string(nil), command...)
	return r.exitCode, r.started, r.err
}

func TestRunTicketCommand_AC1_AC2_チケットのCellの作業ディレクトリとCell名でコマンドを動かす(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "webapp"}, [3]string{"cell-2", "124", "webapp"})
	addUsecaseSourceTarget(t, &ports.cells, "group-cell-2")
	commands := &recordingCellCommands{started: true}

	_, err := (RunTicketCommandUseCase{Cells: ports, Commands: commands}).Execute(context.Background(), RunTicketCommandInput{Issue: "124", Command: []string{"pwd", "-P"}})

	if err != nil {
		t.Fatal(err)
	}
	if commands.resource.WorkingDirectory() != ".paracell/cells/124" || commands.resource.CellName() != "124" {
		t.Fatalf("resource = %#v", commands.resource)
	}
	if !reflect.DeepEqual(commands.command, []string{"pwd", "-P"}) {
		t.Fatalf("command = %#v", commands.command)
	}
	if len(ports.calls) != 0 {
		t.Fatalf("workspace calls = %#v, want none", ports.calls)
	}
}

func TestRunTicketCommand_AC4_コマンドの終了コードを返す(t *testing.T) {
	for _, want := range []int{0, 3} {
		ports := newFakePorts()
		ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "webapp"})
		commands := &recordingCellCommands{exitCode: want, started: true}

		output, err := (RunTicketCommandUseCase{Cells: ports, Commands: commands}).Execute(context.Background(), RunTicketCommandInput{Issue: "123", Command: []string{"true"}})

		if err != nil {
			t.Fatal(err)
		}
		if output.ExitCode != want || !output.Started {
			t.Fatalf("output = %#v, want ExitCode %d and Started", output, want)
		}
		if commands.resource.WorkingDirectory() != "." {
			t.Fatalf("working directory = %q, want the project root", commands.resource.WorkingDirectory())
		}
	}
}

func TestRunTicketCommand_AC6_登録のないチケットと開始していないチケットではコマンドを動かさない(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "webapp"})
	waiting, err := ticket.NewDevelopmentTicket("ticket-waiting", "200", "waiting")
	if err != nil {
		t.Fatal(err)
	}
	ports.cells.Tickets = append(ports.cells.Tickets, waiting)
	commands := &recordingCellCommands{}
	for issue, want := range map[string]string{"999": "issue 999 is not queued", "200": "issue 200 is not started"} {
		_, err := (RunTicketCommandUseCase{Cells: ports, Commands: commands}).Execute(context.Background(), RunTicketCommandInput{Issue: issue, Command: []string{"true"}})

		if !errors.Is(err, domain.ErrNotFound) || !strings.Contains(err.Error(), want) {
			t.Fatalf("issue %s: err = %v, want %q", issue, err, want)
		}
	}
	if commands.runs != 0 {
		t.Fatalf("runs = %d, want 0", commands.runs)
	}
}

func TestRunTicketCommand_AC6_作成に失敗したCellではコマンドを動かさない(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "webapp"})
	ports.cells.Groups[0].FailCreation(cell.CreationStageSource, errors.New("worktree failed"))
	commands := &recordingCellCommands{}

	_, err := (RunTicketCommandUseCase{Cells: ports, Commands: commands}).Execute(context.Background(), RunTicketCommandInput{Issue: "123", Command: []string{"true"}})

	if err == nil || !strings.Contains(err.Error(), "creation is failed") {
		t.Fatalf("err = %v", err)
	}
	if commands.runs != 0 {
		t.Fatalf("runs = %d, want 0", commands.runs)
	}
}

func TestRunTicketCommand_AC6_issueかコマンドがない入力を拒否する(t *testing.T) {
	cases := map[string]struct {
		input RunTicketCommandInput
		want  string
	}{
		"issueがない": {input: RunTicketCommandInput{Command: []string{"true"}}, want: "issue is required"},
		"コマンドがない":  {input: RunTicketCommandInput{Issue: "123"}, want: "command is required"},
		"コマンド名が空":  {input: RunTicketCommandInput{Issue: "123", Command: []string{""}}, want: "command is required"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ports := newFakePorts()
			ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "webapp"})
			commands := &recordingCellCommands{}

			_, err := (RunTicketCommandUseCase{Cells: ports, Commands: commands}).Execute(context.Background(), tc.input)

			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if commands.runs != 0 {
				t.Fatalf("runs = %d, want 0", commands.runs)
			}
		})
	}
}

func TestRunTicketCommand_AC6_コマンドを始められない失敗を文脈つきで返す(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "webapp"})
	commands := &recordingCellCommands{err: errors.New("executable file not found")}

	output, err := (RunTicketCommandUseCase{Cells: ports, Commands: commands}).Execute(context.Background(), RunTicketCommandInput{Issue: "123", Command: []string{"missing"}})

	if err == nil || !strings.Contains(err.Error(), "run command in cell 123: executable file not found") {
		t.Fatalf("err = %v", err)
	}
	if output.Started {
		t.Fatalf("output = %#v, want not Started", output)
	}
}

func TestRunTicketCommand_AC4_始まったコマンドの失敗でも終了コードを返す(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "webapp"})
	commands := &recordingCellCommands{exitCode: 3, started: true, err: errors.New("forward interrupt to sleep: operation not permitted")}

	output, err := (RunTicketCommandUseCase{Cells: ports, Commands: commands}).Execute(context.Background(), RunTicketCommandInput{Issue: "123", Command: []string{"sleep", "10"}})

	if err == nil || !strings.Contains(err.Error(), "run command in cell 123: forward interrupt") {
		t.Fatalf("err = %v", err)
	}
	if output.ExitCode != 3 || !output.Started {
		t.Fatalf("output = %#v, want ExitCode 3 and Started", output)
	}
}
