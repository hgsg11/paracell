package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/adapter/agent"
	"github.com/hgsg11/paracell/internal/engine/adapter/celldir"
	"github.com/hgsg11/paracell/internal/engine/adapter/config"
	"github.com/hgsg11/paracell/internal/engine/adapter/id"
	"github.com/hgsg11/paracell/internal/engine/adapter/process"
	"github.com/hgsg11/paracell/internal/engine/adapter/provider"
	"github.com/hgsg11/paracell/internal/engine/adapter/state"
	"github.com/hgsg11/paracell/internal/engine/adapter/system"
	"github.com/hgsg11/paracell/internal/engine/adapter/workspacefile"
	"github.com/hgsg11/paracell/internal/engine/usecase"
)

func TestNewEngine_AC4_プロジェクトのルートからCLIが使うuse_case一式を組み立てる(t *testing.T) {
	root := t.TempDir()
	runner := system.LoggingRunner{Dir: root}
	wantProviders := provider.NewFactory(runner, root)
	wantConfig := config.NewYAMLConfigAdapter(filepath.Join(root, "paracell.yaml"))
	wantCells := state.NewSQLiteCellAdapter(filepath.Join(root, ".paracell", "state.db"))
	wantDirectory := celldir.NewFilesystemAdapter(root)
	wantHooks := agent.NewClaudeSettingsAdapter(filepath.Join(root, ".claude", "settings.json"))
	wantFiles := workspacefile.NewFilesystemAdapter(root)

	engine := NewEngine(root, runner)

	configPorts := map[string]usecase.ConfigPort{
		"Engine": engine.Config, "Enqueue": engine.Enqueue.Config, "Fork": engine.Fork.Config,
		"Start.Fork": engine.Start.Fork.Config, "EnterRoot": engine.EnterRoot.Config, "Exit": engine.Exit.Config,
	}
	for name, port := range configPorts {
		if port != wantConfig {
			t.Errorf("%s config = %#v, want %#v", name, port, wantConfig)
		}
	}
	if engine.Init.Config != wantConfig {
		t.Errorf("Init config = %#v, want %#v", engine.Init.Config, wantConfig)
	}
	viewQueries := map[string]any{
		"CellViews": engine.CellViews, "QueueViews": engine.QueueViews, "TicketViews": engine.TicketViews,
	}
	for name, views := range viewQueries {
		if views != wantCells {
			t.Errorf("%s = %#v, want %#v", name, views, wantCells)
		}
	}
	cellPorts := map[string]usecase.CellPort{
		"Enqueue": engine.Enqueue.Cells, "Dequeue": engine.Dequeue.Cells, "Start": engine.Start.Cells,
		"Start.Fork": engine.Start.Fork.Cells, "Fork": engine.Fork.Cells, "Clean": engine.Clean.Cells,
		"Done": engine.Done.Cells, "Done.Clean": engine.Done.Clean.Cells, "Abandon": engine.Abandon.Cells,
		"MarkPending": engine.MarkPending.Cells, "MarkReady": engine.MarkReady.Cells, "EnterCell": engine.EnterCell.Cells,
		"RunTicketCommand": engine.RunTicketCommand.Cells,
	}
	for name, cells := range cellPorts {
		if cells != wantCells {
			t.Errorf("%s cells = %#v, want %#v", name, cells, wantCells)
		}
	}
	if engine.Init.Cells != wantCells {
		t.Errorf("Init cells = %#v, want %#v", engine.Init.Cells, wantCells)
	}
	if want := process.NewCellCommandAdapter(root, os.Stdin, os.Stdout, os.Stderr); engine.RunTicketCommand.Commands != want {
		t.Errorf("RunTicketCommand commands = %#v, want %#v", engine.RunTicketCommand.Commands, want)
	}
	providerPorts := map[string]any{
		"Fork.Source": engine.Fork.SourceFactory, "Fork.Container": engine.Fork.ContainerFactory, "Fork.Workspace": engine.Fork.WorkspaceFactory,
		"Start.Fork.Source": engine.Start.Fork.SourceFactory, "Start.Fork.Container": engine.Start.Fork.ContainerFactory, "Start.Fork.Workspace": engine.Start.Fork.WorkspaceFactory,
		"Clean.Source": engine.Clean.SourceFactory, "Clean.Container": engine.Clean.ContainerFactory, "Clean.Workspace": engine.Clean.WorkspaceFactory,
		"Done.Clean.Source": engine.Done.Clean.SourceFactory, "Done.Clean.Container": engine.Done.Clean.ContainerFactory, "Done.Clean.Workspace": engine.Done.Clean.WorkspaceFactory,
		"MarkReady.Notification": engine.MarkReady.NotificationFactory, "EnterCell.Workspace": engine.EnterCell.WorkspaceFactory,
		"EnterRoot.Workspace": engine.EnterRoot.WorkspaceFactory, "Exit.Workspace": engine.Exit.WorkspaceFactory,
	}
	for name, factory := range providerPorts {
		if factory != wantProviders {
			t.Errorf("%s factory = %#v, want %#v", name, factory, wantProviders)
		}
	}
	directories := map[string]usecase.CellDirectoryPort{
		"Fork": engine.Fork.CellDirectory, "Start.Fork": engine.Start.Fork.CellDirectory,
		"Clean": engine.Clean.CellDirectory, "Done.Clean": engine.Done.Clean.CellDirectory,
	}
	for name, directory := range directories {
		if directory != wantDirectory {
			t.Errorf("%s cell directory = %#v, want %#v", name, directory, wantDirectory)
		}
	}
	idGenerators := map[string]usecase.IDGenerator{"Fork": engine.Fork.IDs, "Start.Fork": engine.Start.Fork.IDs, "Enqueue": engine.Enqueue.IDs}
	for name, ids := range idGenerators {
		if ids != (id.RandomGenerator{}) {
			t.Errorf("%s ids = %#v, want id.RandomGenerator", name, ids)
		}
	}
	if engine.Init.AgentHooks != wantHooks {
		t.Errorf("Init agent hooks = %#v, want %#v", engine.Init.AgentHooks, wantHooks)
	}
	if engine.Enqueue.Files != wantFiles {
		t.Errorf("Enqueue files = %#v, want %#v", engine.Enqueue.Files, wantFiles)
	}
}

func TestRun_AC4_コマンドが成功すると終了コード0を返しバージョンを表示する(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	t.Chdir(t.TempDir())

	var code int
	stdout, err := captureStdout(func() error {
		code = Run(context.Background(), []string{"version"})
		return nil
	})

	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("code = %d, want 0", code)
	}
	if !strings.HasPrefix(stdout, AppName+" "+Version+"\n") {
		t.Errorf("stdout = %q, want the version line", stdout)
	}
}

func TestRun_AC4_コマンドが失敗すると終了コード1を返しエラーを標準エラーに表示する(t *testing.T) {
	t.Setenv("PARACELL_ROOT", "")
	t.Chdir(t.TempDir())

	var code int
	stderr, err := captureOutput(&os.Stderr, func() error {
		code = Run(context.Background(), []string{"unsupported"})
		return nil
	})

	if err != nil {
		t.Fatal(err)
	}
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	if !strings.Contains(stderr, `unsupported command "unsupported"`) {
		t.Errorf("stderr = %q, want the unsupported command error", stderr)
	}
}
