package usecase

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/agent"
	"github.com/hgsg11/paracell/internal/domain/template"
)

func TestInitは現在のProject情報から設定を作成して保存する(t *testing.T) {
	ctx := context.Background()
	ports := &fakeInitPorts{}
	uc := InitProjectUseCase{
		Config:     ports,
		Cells:      ports,
		AgentHooks: ports,
	}

	cfg, err := uc.Execute(ctx)

	if err != nil {
		t.Fatalf("initでエラーが返った: %v", err)
	}
	if !ports.saved {
		t.Fatal("設定が保存されなかった")
	}
	if !ports.initialized {
		t.Fatal("state databaseが初期化されなかった")
	}
	if cfg.ProjectName != "" {
		t.Fatalf("project.name = %q, want empty", cfg.ProjectName)
	}
	if cfg.SourceDriverType != template.Git {
		t.Fatalf("providers.source = %q, want %q", cfg.SourceDriverType, template.Git)
	}
	if cfg.ContainerDriverType != template.None {
		t.Fatalf("providers.container = %q, want none", cfg.ContainerDriverType)
	}
	if cfg.WorkspaceDriverType != template.Tmux {
		t.Fatalf("providers.workspace = %q, want %q", cfg.WorkspaceDriverType, template.Tmux)
	}
	if cfg.NotificationDriverType != template.TmuxNotification {
		t.Fatalf("providers.notifications = %q, want %q", cfg.NotificationDriverType, template.TmuxNotification)
	}
	if len(cfg.Templates) != 1 {
		t.Fatalf("templates length = %d, want 1", len(cfg.Templates))
	}
	tmpl := cfg.Templates[0]
	if tmpl.Name != "self" {
		t.Fatalf("template name = %q, want self", tmpl.Name)
	}
	if tmpl.Commander == nil || len(tmpl.Targets) != 1 || tmpl.Targets[0].Name != "repository" || tmpl.Targets[0].Source == nil || tmpl.Targets[0].Source.Base != "main" {
		t.Fatalf("template = %#v", tmpl)
	}
	if windows := tmpl.Commander.Workspace.Windows; len(windows) != 1 || windows[0].Name != "agent" || windows[0].Command != `claude "{{.Command}}"` {
		t.Fatalf("commander windows = %#v", windows)
	}
	if cfg.Prefixes[template.FeatPrefix] != "feat/" || cfg.Prefixes[template.UpdatePrefix] != "update/" || cfg.Prefixes[template.FixPrefix] != "fix/" {
		t.Fatalf("prefixes = %#v", cfg.Prefixes)
	}
}

func TestInitは既存設定を上書きせずStateDatabaseを初期化する(t *testing.T) {
	ctx := context.Background()
	ports := &fakeInitPorts{exists: true}
	uc := InitProjectUseCase{
		Config:     ports,
		Cells:      ports,
		AgentHooks: ports,
	}

	_, err := uc.Execute(ctx)

	if err != nil {
		t.Fatalf("initでエラーが返った: %v", err)
	}
	if ports.saved {
		t.Fatal("既存設定があるのに保存された")
	}
	if !ports.initialized {
		t.Fatal("state databaseが初期化されなかった")
	}
}

func TestInitはStateDatabaseを初期化できない場合に設定を保存しない(t *testing.T) {
	ctx := context.Background()
	ports := &fakeInitPorts{initializeErr: errors.New("migration failed")}
	uc := InitProjectUseCase{Config: ports, Cells: ports, AgentHooks: ports}

	_, err := uc.Execute(ctx)

	if err == nil {
		t.Fatal("state databaseを初期化できないのにエラーが返らなかった")
	}
	if ports.saved {
		t.Fatal("state databaseを初期化できないのに設定が保存された")
	}
}

func TestInitは新しいProjectで設定の保存の後にAgentのHookを入れる(t *testing.T) {
	ports := &fakeInitPorts{}
	uc := InitProjectUseCase{Config: ports, Cells: ports, AgentHooks: ports}

	if _, err := uc.Execute(context.Background()); err != nil {
		t.Fatalf("initでエラーが返った: %v", err)
	}

	wantCalls := []string{"ConfigExists", "Initialize", "SaveConfig", "InstallStatusHooks", "AllowCommands"}
	if !reflect.DeepEqual(ports.calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", ports.calls, wantCalls)
	}
	if !reflect.DeepEqual(ports.installed, [][]agent.AgentStatusHook{agent.AgentStatusHooks()}) {
		t.Fatalf("installed hooks = %#v, want one call with %#v", ports.installed, agent.AgentStatusHooks())
	}
}

func TestInitは既存設定があっても設定を保存せずにAgentのHookを入れる(t *testing.T) {
	ports := &fakeInitPorts{exists: true}
	uc := InitProjectUseCase{Config: ports, Cells: ports, AgentHooks: ports}

	if _, err := uc.Execute(context.Background()); err != nil {
		t.Fatalf("initでエラーが返った: %v", err)
	}

	wantCalls := []string{"ConfigExists", "Initialize", "InstallStatusHooks", "AllowCommands"}
	if !reflect.DeepEqual(ports.calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", ports.calls, wantCalls)
	}
	if len(ports.installed) != 1 || len(ports.installed[0]) != 2 {
		t.Fatalf("installed hooks = %#v, want one call with 2 hooks", ports.installed)
	}
}

func TestInitはHookを入れられないとエラーを返し保存済みの設定は残す(t *testing.T) {
	installErr := errors.New("settings.json is broken")
	ports := &fakeInitPorts{installErr: installErr}
	uc := InitProjectUseCase{Config: ports, Cells: ports, AgentHooks: ports}

	_, err := uc.Execute(context.Background())

	if !errors.Is(err, installErr) {
		t.Fatalf("error = %v, want %v", err, installErr)
	}
	if !ports.saved {
		t.Fatal("hookの導入より前に設定が保存されていない")
	}
}

func TestInitはStateDatabaseを初期化できない場合にHookを入れない(t *testing.T) {
	ports := &fakeInitPorts{initializeErr: errors.New("migration failed")}
	uc := InitProjectUseCase{Config: ports, Cells: ports, AgentHooks: ports}

	if _, err := uc.Execute(context.Background()); err == nil {
		t.Fatal("state databaseを初期化できないのにエラーが返らなかった")
	}

	if len(ports.installed) != 0 {
		t.Fatalf("installed hooks = %#v, want no call", ports.installed)
	}
}

type fakeInitPorts struct {
	exists        bool
	saved         bool
	initialized   bool
	initializeErr error
	installErr    error
	installed     [][]agent.AgentStatusHook
	allowed       [][]string
	calls         []string
}

func (f *fakeInitPorts) ConfigExists(ctx context.Context) (bool, error) {
	f.calls = append(f.calls, "ConfigExists")
	return f.exists, nil
}

func (f *fakeInitPorts) SaveConfig(ctx context.Context, cfg template.Templates) error {
	f.calls = append(f.calls, "SaveConfig")
	f.saved = true
	return nil
}

func (f *fakeInitPorts) Initialize(ctx context.Context) error {
	f.calls = append(f.calls, "Initialize")
	f.initialized = true
	return f.initializeErr
}

func (f *fakeInitPorts) AllowCommands(ctx context.Context, commands []string) error {
	f.calls = append(f.calls, "AllowCommands")
	f.allowed = append(f.allowed, commands)
	return nil
}

func (f *fakeInitPorts) InstallStatusHooks(ctx context.Context, hooks []agent.AgentStatusHook) error {
	f.calls = append(f.calls, "InstallStatusHooks")
	f.installed = append(f.installed, hooks)
	return f.installErr
}
