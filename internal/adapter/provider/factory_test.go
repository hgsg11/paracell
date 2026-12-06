package provider

import (
	"testing"

	"github.com/hgsg11/paracell/internal/adapter/container"
	"github.com/hgsg11/paracell/internal/adapter/notification"
	"github.com/hgsg11/paracell/internal/adapter/review"
	"github.com/hgsg11/paracell/internal/adapter/session"
	"github.com/hgsg11/paracell/internal/adapter/source"
	"github.com/hgsg11/paracell/internal/domain/template"
)

func TestFactoryはDriverTypeからAdapterを作る(t *testing.T) {
	factory := Factory{}
	if got, err := factory.Source(string(template.Git)); err != nil {
		t.Fatal(err)
	} else if _, ok := got.(source.GitSourceAdapter); !ok {
		t.Fatalf("source = %T", got)
	}
	if got, err := factory.Container(string(template.Docker)); err != nil {
		t.Fatal(err)
	} else if _, ok := got.(container.DockerCLIAdapter); !ok {
		t.Fatalf("container = %T", got)
	}
	if got, err := factory.Workspace(string(template.Tmux)); err != nil {
		t.Fatal(err)
	} else if _, ok := got.(session.TmuxAdapter); !ok {
		t.Fatalf("session = %T", got)
	}
	if got, err := factory.Notification(string(template.NoNotification)); err != nil {
		t.Fatal(err)
	} else if _, ok := got.(notification.NoopNotifier); !ok {
		t.Fatalf("notification = %T", got)
	}
	if got, err := factory.Review(template.GitHubReview); err != nil {
		t.Fatal(err)
	} else if _, ok := got.(review.GitHubAdapter); !ok {
		t.Fatalf("review = %T", got)
	}
	if _, err := factory.Review(template.NoReview); err == nil {
		t.Fatal("review none returned an adapter")
	}
}

func TestFactoryは未知のdriver名をどの種類のdriverかが分かるエラーにする(t *testing.T) {
	factory := Factory{}

	_, sourceErr := factory.Source("svn")
	_, containerErr := factory.Container("podman")
	_, workspaceErr := factory.Workspace("screen")
	_, notificationErr := factory.Notification("mail")

	for _, check := range []struct {
		err  error
		want string
	}{
		{sourceErr, `unsupported source driver "svn"`},
		{containerErr, `unsupported container driver "podman"`},
		{workspaceErr, `unsupported session driver "screen"`},
		{notificationErr, `unsupported notification driver "mail"`},
	} {
		if check.err == nil || check.err.Error() != check.want {
			t.Errorf("error = %v, want %q", check.err, check.want)
		}
	}
}
