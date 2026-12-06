package provider

import (
	"fmt"

	"github.com/hgsg11/paracell/internal/adapter/container"
	"github.com/hgsg11/paracell/internal/adapter/notification"
	"github.com/hgsg11/paracell/internal/adapter/review"
	"github.com/hgsg11/paracell/internal/adapter/session"
	"github.com/hgsg11/paracell/internal/adapter/source"
	"github.com/hgsg11/paracell/internal/adapter/system"
	"github.com/hgsg11/paracell/internal/domain/template"
	"github.com/hgsg11/paracell/internal/usecase"
)

type Factory struct {
	Runner system.Runner
	Root   string
}

func NewFactory(runner system.Runner, root string) Factory {
	return Factory{Runner: runner, Root: root}
}

func (f Factory) Source(driver string) (usecase.SourcePort, error) {
	switch template.SourceDriverType(driver) {
	case template.Git:
		return source.NewGitSourceAdapter(f.Runner, f.Root), nil
	default:
		return nil, fmt.Errorf("unsupported source driver %q", driver)
	}
}

func (f Factory) Container(driver string) (usecase.ContainerPort, error) {
	switch template.ContainerDriverType(driver) {
	case template.None:
		return container.NewNoopAdapter(), nil
	case template.Docker:
		return container.NewDockerCLIAdapter(f.Runner, f.Root), nil
	default:
		return nil, fmt.Errorf("unsupported container driver %q", driver)
	}
}

func (f Factory) Workspace(driver string) (usecase.WorkspacePort, error) {
	switch template.WorkspaceDriverType(driver) {
	case template.Tmux:
		return session.NewTmuxAdapter(f.Runner, f.Root), nil
	default:
		return nil, fmt.Errorf("unsupported session driver %q", driver)
	}
}

func (f Factory) Notification(driver string) (usecase.Notifier, error) {
	switch template.NotificationDriverType(driver) {
	case template.NoNotification:
		return notification.NewNoopNotifier(), nil
	case template.TmuxNotification:
		return notification.NewTmuxNotifier(f.Runner), nil
	case template.TerminalNotifierNotification:
		return notification.NewTerminalNotifier(f.Runner), nil
	default:
		return nil, fmt.Errorf("unsupported notification driver %q", driver)
	}
}

func (f Factory) Review(driver template.ReviewDriverType) (usecase.ReviewPort, error) {
	switch driver {
	case template.GitHubReview:
		return review.NewGitHubAdapter(f.Runner, f.Root), nil
	default:
		return nil, fmt.Errorf("unsupported review driver %q", driver)
	}
}
