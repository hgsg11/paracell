package github

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/factory/adapter/command"
	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
)

type fakeRunner struct {
	outputs  []string
	err      error
	callErrs map[int]error
	commands []command.Command
}

func (r *fakeRunner) Output(_ context.Context, cmd command.Command) (string, error) {
	r.commands = append(r.commands, cmd)
	if r.err != nil {
		return "", r.err
	}
	if err := r.callErrs[len(r.commands)]; err != nil {
		return "", err
	}
	output := r.outputs[0]
	r.outputs = r.outputs[1:]
	return output, nil
}

func TestFindPullRequest_AC3_PRがあれば番号を返す(t *testing.T) {
	runner := &fakeRunner{outputs: []string{`{"number":42}`}}
	adapter := Adapter{Runner: runner, Repository: "o/r"}

	lookup, err := adapter.FindPullRequest(context.Background(), "/cells/7")

	if err != nil || !lookup.Found || lookup.Number != 42 {
		t.Fatalf("FindPullRequest = %+v, %v; want PR 42", lookup, err)
	}
}

func TestFindPullRequest_AC3_ほかのエラーは見つからないとせずに返す(t *testing.T) {
	failure := errors.New("gh pr view: exit status 1: could not resolve host")
	adapter := Adapter{Runner: &fakeRunner{err: failure}, Repository: "o/r"}

	lookup, err := adapter.FindPullRequest(context.Background(), "/cells/7")

	if !errors.Is(err, failure) || lookup.Found {
		t.Fatalf("FindPullRequest = %+v, %v; want the gh error", lookup, err)
	}
}

func TestFindPullRequest_AC3_PRがなければ見つからないと返す(t *testing.T) {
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

func TestPullRequestReport_AC3_状態とコメントとレビューを読む(t *testing.T) {
	runner := &fakeRunner{outputs: []string{`{"state":"OPEN","comments":[{"id":"c1","body":"fix","author":{"login":"owner"}}],"reviews":[{"id":"r1","body":"looks off","state":"CHANGES_REQUESTED","author":{"login":"rev"}}]}`}}
	adapter := Adapter{Runner: runner, Repository: "o/r"}

	report, err := adapter.PullRequestReport(context.Background(), 9)

	if err != nil {
		t.Fatal(err)
	}
	want := []ticket.Feedback{{ID: "c1", Author: "owner", Body: "fix"}, {ID: "r1", Author: "rev", Body: "CHANGES_REQUESTED\nlooks off"}}
	if report.State != "OPEN" || !slices.Equal(report.Feedback, want) {
		t.Fatalf("report = %+v", report)
	}
}

func TestPullRequestReport_AC3_ghの失敗をPR番号付きで返す(t *testing.T) {
	failure := errors.New("gh: not logged in")
	adapter := Adapter{Runner: &fakeRunner{err: failure}, Repository: "o/r"}

	_, err := adapter.PullRequestReport(context.Background(), 9)

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "9") {
		t.Fatalf("error = %v, want the gh error with PR 9", err)
	}
}

func TestPullRequestReport_AC3_不正なJSONはエラーにする(t *testing.T) {
	adapter := Adapter{Runner: &fakeRunner{outputs: []string{"not json"}}, Repository: "o/r"}

	_, err := adapter.PullRequestReport(context.Background(), 9)

	if err == nil {
		t.Fatal("PullRequestReport accepted invalid JSON")
	}
}

func TestFindPullRequest_AC3_不正なJSONはエラーにする(t *testing.T) {
	adapter := Adapter{Runner: &fakeRunner{outputs: []string{"not json"}}, Repository: "o/r"}

	lookup, err := adapter.FindPullRequest(context.Background(), "/cells/7")

	if err == nil || lookup.Found {
		t.Fatalf("FindPullRequest = %+v, %v; want an error", lookup, err)
	}
}
