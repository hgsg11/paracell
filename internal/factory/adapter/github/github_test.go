package github

import (
	"context"
	"errors"
	"fmt"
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

func TestSelectedIssues_AC3_作者ごとに選択条件でissueを読み重複を除く(t *testing.T) {
	runner := &fakeRunner{outputs: []string{
		`[{"number":5,"createdAt":"2026-12-01T00:00:00Z","labels":[{"name":"ready"}]}]`,
		`[{"number":5,"createdAt":"2026-12-01T00:00:00Z","labels":[]},{"number":6,"createdAt":"2026-12-02T00:00:00Z","labels":[]}]`,
	}}
	adapter := Adapter{Runner: runner, Repository: "o/r", Authors: []string{"a", "b"}, Labels: []string{"ready"}, CreatedSince: "2026-11-01"}

	issues, err := adapter.SelectedIssues(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 2 || issues[0].Number != "5" || !slices.Equal(issues[0].Labels, []string{"ready"}) || issues[1].Number != "6" {
		t.Fatalf("issues = %+v", issues)
	}
	want := []string{
		"issue list --repo o/r --state open --limit 1000 --json number,labels,createdAt --author a --label ready --search created:>=2026-11-01",
		"issue list --repo o/r --state open --limit 1000 --json number,labels,createdAt --author b --label ready --search created:>=2026-11-01",
	}
	if got := commandArgs(runner.commands); !slices.Equal(got, want) {
		t.Fatalf("args = %q, want %q", got, want)
	}
}

func commandArgs(commands []command.Command) []string {
	var args []string
	for _, cmd := range commands {
		args = append(args, strings.Join(cmd.Args, " "))
	}
	return args
}

func TestSelectedIssues_AC3_作者がなければauthorを付けずに1回だけ読む(t *testing.T) {
	runner := &fakeRunner{outputs: []string{`[{"number":5,"createdAt":"2026-12-01T00:00:00Z","labels":[]}]`}}
	adapter := Adapter{Runner: runner, Repository: "o/r"}

	issues, err := adapter.SelectedIssues(context.Background())

	if err != nil || len(issues) != 1 {
		t.Fatalf("SelectedIssues = %+v, %v", issues, err)
	}
	want := []string{"issue list --repo o/r --state open --limit 1000 --json number,labels,createdAt"}
	if got := commandArgs(runner.commands); !slices.Equal(got, want) {
		t.Fatalf("args = %q, want %q", got, want)
	}
}

func TestSelectedIssues_AC3_ghの失敗をリポジトリ付きで返す(t *testing.T) {
	failure := errors.New("gh: not logged in")
	adapter := Adapter{Runner: &fakeRunner{err: failure}, Repository: "o/r"}

	_, err := adapter.SelectedIssues(context.Background())

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "o/r") {
		t.Fatalf("error = %v, want the gh error with the repository", err)
	}
}

func TestSelectedIssues_AC3_上限に達したら切り捨てずにエラーにする(t *testing.T) {
	records := make([]string, issueListLimit)
	for i := range records {
		records[i] = fmt.Sprintf(`{"number":%d,"createdAt":"2026-12-01T00:00:00Z","labels":[]}`, i+1)
	}
	adapter := Adapter{Runner: &fakeRunner{outputs: []string{"[" + strings.Join(records, ",") + "]"}}, Repository: "o/r"}

	issues, err := adapter.SelectedIssues(context.Background())

	if err == nil || issues != nil {
		t.Fatalf("SelectedIssues = %d issues, %v; want an error", len(issues), err)
	}
}

func TestReportQueueRejected_AC3_コメントして失敗ラベルを付ける(t *testing.T) {
	runner := &fakeRunner{outputs: []string{"", ""}}
	adapter := Adapter{Runner: runner, Repository: "o/r", FailedLabel: "factory-failed"}

	err := adapter.ReportQueueRejected(context.Background(), "7", "RESULT: rejected")

	if err != nil {
		t.Fatal(err)
	}
	if len(runner.commands) != 2 || !strings.Contains(runner.commands[0].Stdin, "RESULT: rejected") || !strings.HasPrefix(runner.commands[0].Stdin, ticket.AgentMarker) {
		t.Fatalf("commands = %+v", runner.commands)
	}
	if got := strings.Join(runner.commands[1].Args, " "); got != "issue edit 7 --repo o/r --add-label factory-failed" {
		t.Fatalf("label args = %q", got)
	}
}

func TestRequestHumanHelp_AC3_理由と再開と中止のsignalをコメントする(t *testing.T) {
	runner := &fakeRunner{outputs: []string{""}}
	adapter := Adapter{Runner: runner, Repository: "o/r"}

	err := adapter.RequestHumanHelp(context.Background(), "8", "claude exited with status 1")

	if err != nil {
		t.Fatal(err)
	}
	body := runner.commands[0].Stdin
	for _, part := range []string{
		"claude exited with status 1",
		"temporal workflow signal --workflow-id ticket-8 --name ticket.retry",
		"temporal workflow signal --workflow-id ticket-8 --name ticket.abandon",
	} {
		if !strings.Contains(body, part) {
			t.Errorf("comment body does not contain %q:\n%s", part, body)
		}
	}
	if !strings.HasPrefix(body, ticket.AgentMarker) {
		t.Errorf("comment body does not start with the agent marker:\n%s", body)
	}
	if got := strings.Join(runner.commands[0].Args, " "); got != "issue comment 8 --repo o/r --body-file -" {
		t.Fatalf("args = %q", got)
	}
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

func TestReportQueueRejected_AC3_agentのエラーが空ならその節を書かない(t *testing.T) {
	runner := &fakeRunner{outputs: []string{"", ""}}
	adapter := Adapter{Runner: runner, Repository: "o/r", FailedLabel: "factory-failed"}

	err := adapter.ReportQueueRejected(context.Background(), "7", "")

	if err != nil {
		t.Fatal(err)
	}
	if body := runner.commands[0].Stdin; strings.Contains(body, "The queue agent failed") {
		t.Fatalf("comment body has the agent error block:\n%s", body)
	}
}

func TestReportQueueRejected_AC3_コメントに失敗したらラベルを付けずにエラーを返す(t *testing.T) {
	failure := errors.New("gh: not logged in")
	runner := &fakeRunner{err: failure}
	adapter := Adapter{Runner: runner, Repository: "o/r", FailedLabel: "factory-failed"}

	err := adapter.ReportQueueRejected(context.Background(), "7", "RESULT: rejected")

	if !errors.Is(err, failure) {
		t.Fatalf("error = %v, want the comment error", err)
	}
	if got := commandArgs(runner.commands); len(got) != 1 || !strings.HasPrefix(got[0], "issue comment 7") {
		t.Fatalf("commands = %q, want only the comment", got)
	}
}

func TestReportQueueRejected_AC3_ラベルに失敗したらエラーを返す(t *testing.T) {
	failure := errors.New("gh: label not found")
	runner := &fakeRunner{outputs: []string{""}, callErrs: map[int]error{2: failure}}
	adapter := Adapter{Runner: runner, Repository: "o/r", FailedLabel: "factory-failed"}

	err := adapter.ReportQueueRejected(context.Background(), "7", "RESULT: rejected")

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "factory-failed") {
		t.Fatalf("error = %v, want the label error", err)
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
