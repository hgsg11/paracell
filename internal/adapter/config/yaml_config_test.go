package config

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/template"
)

func TestYAMLConfigは新しいTemplateDomainへ変換する(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paracell.yaml")
	data := []byte(`project:
  name: sample
providers:
  source: git
  container: docker
  workspace: tmux
  notifications: tmux
prefixes:
  feat: feature/
  urgent: urgent/
templates:
  feat:
    commanderCell:
      name: workspace
      workspace:
        windows:
          - name: shell
            command: echo {{.Issue}}
    targets:
      app:
        source:
          path: .
          base: main
        containers:
          web:
            environment:
              B: two
              A: one
            files:
              /workspace: .
          worker: {}
`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := (YAMLConfigAdapter{Path: path}).Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.ProjectName != "sample" || got.ContainerDriverType != template.Docker {
		t.Fatalf("templates = %#v", got)
	}
	if got.Prefixes[template.FeatPrefix] != "feature/" || got.Prefixes[template.FixPrefix] != "fix/" || got.Prefixes["urgent"] != "urgent/" {
		t.Fatalf("prefixes = %#v", got.Prefixes)
	}
	if got.Prefixes[template.UpdatePrefix] != "update/" {
		t.Fatalf("default update prefix = %q, want update/", got.Prefixes[template.UpdatePrefix])
	}
	resolved, err := got.Resolve("feat", template.NewTemplateVars("42", "42", "", ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved.Targets) != 1 || resolved.Targets[0].Name != "app" || len(resolved.Targets[0].Containers) != 2 || resolved.Targets[0].Containers[0].Mode != template.Target {
		t.Fatalf("targets = %#v", resolved.Targets)
	}
	if resolved.Targets[0].Containers[0].Environments[0].Name != "A" || resolved.Targets[0].Containers[0].Mounts[0].TargetPath != "/workspace" {
		t.Fatalf("container = %#v", resolved.Targets[0].Containers)
	}
	if resolved.Commander.Workspace.Windows[0].Command != "echo 42" {
		t.Fatalf("workspace = %#v, err = %v", resolved.Commander.Workspace, err)
	}
}

func TestYAMLConfigは削除された継承フィールドを移行方法付きで拒否する(t *testing.T) {
	for _, field := range []string{"extends: base", "abstract: true"} {
		path := filepath.Join(t.TempDir(), "paracell.yaml")
		data := []byte(`project:
  name: sample
providers:
  source: git
  workspace: tmux
templates:
  feat:
    ` + field + `
    commanderCell:
      name: workspace
      workspace:
        windows: []
`)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := NewYAMLConfigAdapter(path).Load(context.Background())
		name := strings.SplitN(field, ":", 2)[0]
		if err == nil {
			t.Fatalf("%s: Load must fail", field)
		}
		for _, want := range []string{`template "feat"`, `"` + name + `"`, "removed", "directly in each template"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("%s: error %q does not contain %q", field, err, want)
			}
		}
	}
}

func TestYAMLConfigはCommanderCell構成を読み込み解決する(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paracell.yaml")
	data := []byte(`project:
  name: sample
providers:
  source: git
  container: docker
  workspace: tmux
templates:
  multi:
    commanderCell:
      name: workspace
      workspace:
        windows:
          - name: agent
            command: 'codex {{.Command}}'
    targets:
      api:
        source:
          path: services/api
          base: origin/main
        containers:
          app:
            environment:
              PORT: '8080'
          worker: {}
      docs:
        source:
          path: docs
    dependencies: [postgres]
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := (YAMLConfigAdapter{Path: path}).Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := got.Resolve("multi", template.NewTemplateVars("113", "113", "sample", "make test"))
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Commander == nil || resolved.Commander.Name != "workspace" || len(resolved.Targets) != 2 || len(resolved.Dependencies) != 1 {
		t.Fatalf("resolved template structure = %#v", resolved)
	}
	if resolved.Commander.Workspace.Windows[0].Command != "codex make test" {
		t.Fatalf("workspace command = %q", resolved.Commander.Workspace.Windows[0].Command)
	}
	api := resolved.Targets[0]
	if api.Name != "api" || api.Source == nil || api.Source.Path != "services/api" || len(api.Containers) != 2 || api.Containers[0].Environments[0].Value != "8080" || resolved.Dependencies[0].Name != "postgres" {
		t.Fatalf("resolved api target = %#v", api)
	}
}

func TestYAMLConfigはTarget依存関係を設定させない(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paracell.yaml")
	data := []byte(`project: {name: sample}
providers: {source: git, workspace: tmux}
templates:
  multi:
    commanderCell:
      name: workspace
      workspace: {windows: []}
    targets:
      api:
        source: {path: .}
        dependencies: [missing]
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (YAMLConfigAdapter{Path: path}).Load(context.Background()); err == nil {
		t.Fatal("TargetCell dependency link was accepted")
	}
}

func TestYAMLConfigはDependencyに名前以外の設定を許さない(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paracell.yaml")
	data := []byte(`project: {name: sample}
providers: {source: git, workspace: tmux}
templates:
  feature:
    commanderCell: {name: workspace, workspace: {windows: []}}
    dependencies:
      - name: database
        container: {}
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewYAMLConfigAdapter(path).Load(context.Background()); err == nil {
		t.Fatal("DependencyCell configuration object was accepted")
	}
}

func TestYAMLConfigはCommanderCell構成をSaveConfig後も維持する(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paracell.yaml")
	input := []byte(`project: {name: sample}
providers: {source: git, workspace: tmux}
templates:
  multi:
    commanderCell:
      name: workspace
      workspace: {windows: []}
    targets:
      api: {source: {path: services/api}}
`)
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	adapter := YAMLConfigAdapter{Path: path}
	cfg, err := adapter.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := adapter.SaveConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := adapter.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := reloaded.Resolve("multi", template.NewTemplateVars("113", "113", "sample", ""))
	if err != nil || resolved.Commander == nil || len(resolved.Targets) != 1 || resolved.Targets[0].Source == nil {
		t.Fatalf("commander template did not survive config save/load: %#v, %v", resolved, err)
	}
}

func TestYAMLConfigNotificationDrivers(t *testing.T) {
	for _, value := range []string{"terminal-notifier", "tmux", "none", "", "invalid"} {
		t.Run(value, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "paracell.yaml")
			data := "project: {name: sample}\nproviders:\n  source: git\n  workspace: tmux\n  notifications: " + value + "\ntemplates: {}\n"
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := NewYAMLConfigAdapter(path).Load(context.Background())
			if value == "invalid" {
				if err == nil {
					t.Fatal("invalid notification driver accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := value
			if want == "" {
				want = "none"
			}
			if string(cfg.NotificationDriverType) != want {
				t.Fatalf("notification driver = %q, want %q", cfg.NotificationDriverType, want)
			}
		})
	}
}

func TestParacellYAMLUsesPeerCellDefinitions(t *testing.T) {
	path := filepath.Join("..", "..", "..", "paracell.yaml")
	cfg, err := NewYAMLConfigAdapter(path).Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names, err := cfg.SelectableNames()
	if err != nil {
		t.Fatal(err)
	}
	var resolved template.ResolvedTemplate
	found := false
	for _, name := range names {
		candidate, err := cfg.Resolve(name, template.NewTemplateVars("126", "126", "paracell", "test"))
		if err != nil {
			t.Fatal(err)
		}
		if len(candidate.Targets) == 1 && candidate.Targets[0].Name == "repository" && len(candidate.Dependencies) == 0 {
			resolved = candidate
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no template defines the repository target without dependencies")
	}
	if resolved.Commander == nil || len(resolved.Targets) != 1 || resolved.Targets[0].Name != "repository" || len(resolved.Dependencies) != 0 {
		t.Fatalf("resolved peer template = %#v", resolved)
	}
}

func TestYAMLConfigはWorkspaceCopyを読み込み保存後も維持する(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paracell.yaml")
	data := []byte(`project: {name: sample}
providers: {source: git, workspace: tmux}
workspace:
  copy:
    - .claude/
    - .env.local
templates: {}
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	adapter := NewYAMLConfigAdapter(path)
	cfg, err := adapter.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{".claude", ".env.local"}; !reflect.DeepEqual(cfg.WorkspaceCopy, want) {
		t.Fatalf("workspace copy = %#v, want %#v", cfg.WorkspaceCopy, want)
	}
	if err := adapter.SaveConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := adapter.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.WorkspaceCopy, cfg.WorkspaceCopy) {
		t.Fatalf("workspace copy after save = %#v", reloaded.WorkspaceCopy)
	}
}

func TestYAMLConfigは不正なWorkspaceCopyを拒否する(t *testing.T) {
	for name, workspace := range map[string]string{
		"absolute":    "{copy: [/etc/passwd]}",
		"outside":     "{copy: [../secret]}",
		"outside2":    "{copy: [a/../../secret]}",
		"workspace":   "{copy: [.]}",
		"unknown key": "{copy: [.claude], link: [.env]}",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "paracell.yaml")
			data := "project: {name: sample}\nproviders: {source: git, workspace: tmux}\nworkspace: " + workspace + "\ntemplates: {}\n"
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := NewYAMLConfigAdapter(path).Load(context.Background()); err == nil {
				t.Fatalf("workspace %s was accepted", workspace)
			}
		})
	}
}

func TestYAMLConfigはprovidersのreviewを読み省略をnoneにする(t *testing.T) {
	for value, want := range map[string]template.ReviewDriverType{"": template.NoReview, "  review: none\n": template.NoReview, "  review: github\n": template.GitHubReview} {
		path := filepath.Join(t.TempDir(), "paracell.yaml")
		data := "project:\n  name: sample\nproviders:\n  source: git\n  workspace: tmux\n" + value + "templates: {}\n"
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		templates, err := NewYAMLConfigAdapter(path).Load(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if templates.ReviewDriverType != want {
			t.Fatalf("%q: review = %q, want %q", value, templates.ReviewDriverType, want)
		}
	}
	path := filepath.Join(t.TempDir(), "paracell.yaml")
	if err := os.WriteFile(path, []byte("providers:\n  source: git\n  workspace: tmux\n  review: gitlab\ntemplates: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewYAMLConfigAdapter(path).Load(context.Background()); err == nil || !strings.Contains(err.Error(), "review") {
		t.Fatalf("error = %v", err)
	}
}
