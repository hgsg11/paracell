package githubpr

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/factory/adapter/command"
	"github.com/hgsg11/paracell/internal/factory/domain/port"
)

type fakeRunner struct {
	outputs  []string
	err      error
	commands []command.Command
}

func (r *fakeRunner) Output(_ context.Context, cmd command.Command) (string, error) {
	r.commands = append(r.commands, cmd)
	if r.err != nil {
		return "", r.err
	}
	output := r.outputs[0]
	r.outputs = r.outputs[1:]
	return output, nil
}

func TestFindPullRequest_AC1_PRがあれば番号を返す(t *testing.T) {
	runner := &fakeRunner{outputs: []string{`{"number":42}`}}
	adapter := Adapter{Runner: runner, Repository: "o/r"}

	lookup, err := adapter.FindPullRequest(context.Background(), "/cells/7")

	if err != nil || !lookup.Found || lookup.Number != 42 {
		t.Fatalf("FindPullRequest = %+v, %v; want PR 42", lookup, err)
	}
}

func TestFindPullRequest_AC1_ほかのエラーは見つからないとせずに返す(t *testing.T) {
	failure := errors.New("gh pr view: exit status 1: could not resolve host")
	adapter := Adapter{Runner: &fakeRunner{err: failure}, Repository: "o/r"}

	lookup, err := adapter.FindPullRequest(context.Background(), "/cells/7")

	if !errors.Is(err, failure) || lookup.Found {
		t.Fatalf("FindPullRequest = %+v, %v; want the gh error", lookup, err)
	}
}

func TestFindPullRequest_AC1_PRがなければ見つからないと返す(t *testing.T) {
	runner := &fakeRunner{err: errors.New("gh pr view: exit status 1: no pull requests found for branch \"feat/7\"")}
	adapter := Adapter{Runner: runner, Repository: "o/r"}

	lookup, err := adapter.FindPullRequest(context.Background(), "/cells/7")

	if err != nil || lookup.Found {
		t.Fatalf("FindPullRequest = %+v, %v; want not found", lookup, err)
	}
	if runner.commands[0].Dir != "/cells/7" {
		t.Fatalf("dir = %q", runner.commands[0].Dir)
	}
}

func TestPullRequestState_AC1_gh_pr_viewで状態だけを読んで返す(t *testing.T) {
	runner := &fakeRunner{outputs: []string{`{"state":"OPEN"}`}}
	adapter := Adapter{Runner: runner, Repository: "o/r"}

	state, err := adapter.PullRequestState(context.Background(), 9)

	if err != nil || state != port.PullRequestOpen {
		t.Fatalf("PullRequestState = %q, %v; want OPEN", state, err)
	}
	want := []string{"pr", "view", "9", "--repo", "o/r", "--json", "state"}
	if runner.commands[0].Name != "gh" || !slices.Equal(runner.commands[0].Args, want) {
		t.Fatalf("command = %+v, want gh %v", runner.commands[0], want)
	}
}

func TestPullRequestState_AC1_ghの失敗をPR番号付きで返す(t *testing.T) {
	failure := errors.New("gh: not logged in")
	adapter := Adapter{Runner: &fakeRunner{err: failure}, Repository: "o/r"}

	_, err := adapter.PullRequestState(context.Background(), 9)

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "9") {
		t.Fatalf("error = %v, want the gh error with PR 9", err)
	}
}

func TestPullRequestState_AC1_不正なJSONはエラーにする(t *testing.T) {
	adapter := Adapter{Runner: &fakeRunner{outputs: []string{"not json"}}, Repository: "o/r"}

	_, err := adapter.PullRequestState(context.Background(), 9)

	if err == nil {
		t.Fatal("PullRequestState accepted invalid JSON")
	}
}

func TestPullRequestState_AC2_未知の状態はPR番号付きのエラーにする(t *testing.T) {
	adapter := Adapter{Runner: &fakeRunner{outputs: []string{`{"state":"DRAFT"}`}}, Repository: "o/r"}

	_, err := adapter.PullRequestState(context.Background(), 9)

	if err == nil || !strings.Contains(err.Error(), "DRAFT") || !strings.Contains(err.Error(), "9") {
		t.Fatalf("error = %v, want the unknown state of PR 9", err)
	}
}

func TestFindPullRequest_AC1_不正なJSONはエラーにする(t *testing.T) {
	adapter := Adapter{Runner: &fakeRunner{outputs: []string{"not json"}}, Repository: "o/r"}

	lookup, err := adapter.FindPullRequest(context.Background(), "/cells/7")

	if err == nil || lookup.Found {
		t.Fatalf("FindPullRequest = %+v, %v; want an error", lookup, err)
	}
}
