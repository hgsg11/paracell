package usecase

import (
	"context"

	"github.com/hgsg11/paracell/internal/domain/agent"
	"github.com/hgsg11/paracell/internal/domain/template"
)

type InitProjectUseCase struct {
	Config     InitConfigPort
	Cells      CellInitializer
	AgentHooks AgentHookPort
}

// Execute saves paracell.yaml only when it does not exist yet, and installs the
// agent status hooks in both cases. The hooks come after the config so that a
// failed hook install leaves the config in place and a rerun only adds the hooks.
func (u InitProjectUseCase) Execute(ctx context.Context) (template.Templates, error) {
	exists, err := u.Config.ConfigExists(ctx)
	if err != nil {
		return template.Templates{}, err
	}
	if err := u.Cells.Initialize(ctx); err != nil {
		return template.Templates{}, err
	}
	cfg := template.Templates{}
	if !exists {
		cfg, err = u.saveDefaultConfig(ctx)
		if err != nil {
			return template.Templates{}, err
		}
	}
	if err := u.AgentHooks.InstallStatusHooks(ctx, agent.AgentStatusHooks()); err != nil {
		return template.Templates{}, err
	}
	if err := u.AgentHooks.AllowCommands(ctx, agent.AgentAllowedCommands()); err != nil {
		return template.Templates{}, err
	}
	return cfg, nil
}

func (u InitProjectUseCase) saveDefaultConfig(ctx context.Context) (template.Templates, error) {
	workspaceDriver, err := template.NewWorkspaceDriverType("tmux")
	if err != nil {
		return template.Templates{}, err
	}
	sourceDriver, err := template.NewSourceDriverType("git")
	if err != nil {
		return template.Templates{}, err
	}
	notificationDriver, err := template.NewNotificationDriverType("tmux")
	if err != nil {
		return template.Templates{}, err
	}
	names := []string{"self"}
	items := make([]template.Template, 0, len(names))
	for _, name := range names {
		source, err := template.NewSourceTemplate(".", "main")
		if err != nil {
			return template.Templates{}, err
		}
		target, err := template.NewTargetCellSpec("repository", &source, nil)
		if err != nil {
			return template.Templates{}, err
		}
		agentWindow, err := template.NewWindow("agent", `claude "{{.Command}}"`)
		if err != nil {
			return template.Templates{}, err
		}
		commander, err := template.NewCommanderCellSpec("workspace", template.NewWorkspaceTemplate([]template.Window{agentWindow}))
		if err != nil {
			return template.Templates{}, err
		}
		tmpl, err := template.NewUnresolvedTemplate(name, &commander, []template.TargetCellSpec{target}, nil)
		if err != nil {
			return template.Templates{}, err
		}
		items = append(items, tmpl)
	}
	cfg, err := template.NewTemplates("", items, workspaceDriver, template.NewContainerDriverType(""), sourceDriver, notificationDriver, nil, nil)
	if err != nil {
		return template.Templates{}, err
	}
	if err := u.Config.SaveConfig(ctx, cfg); err != nil {
		return template.Templates{}, err
	}
	return cfg, nil
}
