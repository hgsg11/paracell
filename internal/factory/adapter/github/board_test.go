package github

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/factory/adapter/command"
	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
)

const (
	firstBoardPage = `{"data":{"user":{"projectV2":{"id":"P1","field":{"id":"F1","options":[{"id":"o-ready","name":"実装待ち"},{"id":"o-queued","name":"キュー済み"}]},
"items":{"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":[
{"id":"I5","fieldValueByName":{"name":"実装待ち"},"content":{"number":5,"createdAt":"2026-12-01T00:00:00Z","state":"OPEN","stateReason":null,"repository":{"nameWithOwner":"o/r"},"labels":{"nodes":[{"name":"要対応"}]}}},
{"id":"I9","fieldValueByName":{"name":"実装待ち"},"content":{"number":9,"createdAt":"2026-12-01T00:00:00Z","state":"OPEN","repository":{"nameWithOwner":"o/other"},"labels":{"nodes":[]}}},
{"id":"D1","fieldValueByName":{"name":"実装待ち"},"content":{}}]}}}}}`
	secondBoardPage = `{"data":{"user":{"projectV2":{"id":"P1","field":{"id":"F1","options":[{"id":"o-ready","name":"実装待ち"},{"id":"o-queued","name":"キュー済み"}]},
"items":{"pageInfo":{"hasNextPage":false,"endCursor":"c2"},"nodes":[
{"id":"I6","fieldValueByName":null,"content":{"number":6,"createdAt":"2026-12-02T00:00:00Z","state":"CLOSED","stateReason":"NOT_PLANNED","repository":{"nameWithOwner":"o/r"},"labels":{"nodes":[]}}}]}}}}}`
)

func newBoardAdapter(runner Runner) BoardAdapter {
	return BoardAdapter{Runner: runner, Repository: "o/r", Owner: "hgsg11", ProjectNumber: 1, StatusField: "Status", FailureLabel: "要対応"}
}

func argValue(cmd command.Command, name string) string {
	for i, arg := range cmd.Args {
		if (arg == "-f" || arg == "-F") && i+1 < len(cmd.Args) && strings.HasPrefix(cmd.Args[i+1], name+"=") {
			return strings.TrimPrefix(cmd.Args[i+1], name+"=")
		}
	}
	return ""
}

func TestBoardIssues_AC2_ボードの全ページからリポジトリのissueを列とラベルと状態付きで読む(t *testing.T) {
	runner := &fakeRunner{outputs: []string{firstBoardPage, secondBoardPage}}

	issues, err := newBoardAdapter(runner).BoardIssues(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	want := ticket.Issues{
		{Number: "5", Column: "実装待ち", State: ticket.IssueOpen, Labels: []string{"要対応"}, CreatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
		{Number: "6", State: ticket.IssueClosedAsNotPlanned, Labels: []string{}, CreatedAt: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)},
	}
	if len(issues) != len(want) {
		t.Fatalf("issues = %+v, want %+v", issues, want)
	}
	for i := range want {
		got := issues[i]
		if got.Number != want[i].Number || got.Column != want[i].Column || got.State != want[i].State || !slices.Equal(got.Labels, want[i].Labels) || !got.CreatedAt.Equal(want[i].CreatedAt) {
			t.Fatalf("issue %d = %+v, want %+v", i, got, want[i])
		}
	}
	first, second := runner.commands[0], runner.commands[1]
	if first.Name != "gh" || first.Args[0] != "api" || first.Args[1] != "graphql" || argValue(first, "owner") != "hgsg11" || argValue(first, "number") != "1" || argValue(first, "field") != "Status" || argValue(first, "cursor") != "" {
		t.Fatalf("first page command = %+v", first)
	}
	if argValue(second, "cursor") != "c1" {
		t.Fatalf("second page cursor = %q, want c1", argValue(second, "cursor"))
	}
}

func TestBoardIssues_AC2_ボードがなければエラーにする(t *testing.T) {
	runner := &fakeRunner{outputs: []string{`{"data":{"user":{"projectV2":null}}}`}}

	_, err := newBoardAdapter(runner).BoardIssues(context.Background())

	if err == nil || !strings.Contains(err.Error(), "project hgsg11/1 not found") {
		t.Fatalf("error = %v, want the missing project", err)
	}
}

func TestBoardIssues_AC2_Statusフィールドがなければエラーにする(t *testing.T) {
	runner := &fakeRunner{outputs: []string{`{"data":{"user":{"projectV2":{"id":"P1","field":null,"items":{"nodes":[]}}}}}`}}

	_, err := newBoardAdapter(runner).BoardIssues(context.Background())

	if err == nil || !strings.Contains(err.Error(), "no single select field Status") {
		t.Fatalf("error = %v, want the missing field", err)
	}
}

func TestBoardIssues_AC2_ghの失敗をボード付きで返す(t *testing.T) {
	failure := errors.New("gh: missing the project scope")

	_, err := newBoardAdapter(&fakeRunner{err: failure}).BoardIssues(context.Background())

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "hgsg11/1") {
		t.Fatalf("error = %v, want the gh error with the project", err)
	}
}

func TestBoardIssues_AC2_JSONでない出力をボード付きのエラーにする(t *testing.T) {
	runner := &fakeRunner{outputs: []string{"not json"}}

	_, err := newBoardAdapter(runner).BoardIssues(context.Background())

	if err == nil || !strings.Contains(err.Error(), "hgsg11/1") {
		t.Fatalf("error = %v, want a read error with the project", err)
	}
}

func TestBoardIssues_AC2_未知のissueの状態をissue付きのエラーにする(t *testing.T) {
	page := `{"data":{"user":{"projectV2":{"id":"P1","field":{"id":"F1","options":[]},"items":{"pageInfo":{"hasNextPage":false},"nodes":[
{"id":"I5","fieldValueByName":{"name":"実装待ち"},"content":{"number":5,"state":"LOCKED","repository":{"nameWithOwner":"o/r"},"labels":{"nodes":[]}}}]}}}}}`

	_, err := newBoardAdapter(&fakeRunner{outputs: []string{page}}).BoardIssues(context.Background())

	if err == nil || !strings.Contains(err.Error(), "read issue 5") || !strings.Contains(err.Error(), "LOCKED") {
		t.Fatalf("error = %v, want the unknown state of issue 5", err)
	}
}

func TestMoveCard_AC3_issueのカードのStatusを列の選択肢に変える(t *testing.T) {
	runner := &fakeRunner{outputs: []string{firstBoardPage, secondBoardPage, ""}}

	err := newBoardAdapter(runner).MoveCard(context.Background(), "5", "キュー済み")

	if err != nil {
		t.Fatal(err)
	}
	if len(runner.commands) != 3 {
		t.Fatalf("commands = %d, want two reads and one update", len(runner.commands))
	}
	update := runner.commands[2]
	if !strings.Contains(argValue(update, "query"), "updateProjectV2ItemFieldValue") || argValue(update, "project") != "P1" || argValue(update, "item") != "I5" || argValue(update, "field") != "F1" || argValue(update, "option") != "o-queued" {
		t.Fatalf("update command = %+v", update.Args)
	}
}

func TestMoveCard_AC3_すでにその列なら書かない(t *testing.T) {
	runner := &fakeRunner{outputs: []string{firstBoardPage, secondBoardPage}}

	err := newBoardAdapter(runner).MoveCard(context.Background(), "5", "実装待ち")

	if err != nil || len(runner.commands) != 2 {
		t.Fatalf("MoveCard = %v after %d commands, want no update", err, len(runner.commands))
	}
}

func TestMoveCard_AC3_選択肢かカードがなければエラーにする(t *testing.T) {
	cases := map[string]struct {
		issue   string
		column  string
		message string
	}{
		"選択肢がない":   {"5", "実装中", `no option "実装中"`},
		"カードがない":   {"7", "キュー済み", "the issue is not on project hgsg11/1"},
		"別リポジトリだけ": {"9", "キュー済み", "the issue is not on project hgsg11/1"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			runner := &fakeRunner{outputs: []string{firstBoardPage, secondBoardPage}}

			err := newBoardAdapter(runner).MoveCard(context.Background(), tc.issue, tc.column)

			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error = %v, want it to mention %q", err, tc.message)
			}
		})
	}
}

func TestMoveCard_AC3_更新の失敗を返す(t *testing.T) {
	failure := errors.New("gh: forbidden")
	runner := &fakeRunner{outputs: []string{firstBoardPage, secondBoardPage}, callErrs: map[int]error{3: failure}}

	err := newBoardAdapter(runner).MoveCard(context.Background(), "5", "キュー済み")

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "update field Status of project hgsg11/1") {
		t.Fatalf("error = %v, want the update error", err)
	}
}

func TestIssueLabels_AC5_issueのラベルを読む(t *testing.T) {
	runner := &fakeRunner{outputs: []string{`{"labels":[{"name":"要対応"},{"name":"bug"}]}`}}

	labels, err := newBoardAdapter(runner).IssueLabels(context.Background(), "5")

	if err != nil || !slices.Equal(labels, []string{"要対応", "bug"}) {
		t.Fatalf("IssueLabels = %v, %v", labels, err)
	}
	if got := strings.Join(runner.commands[0].Args, " "); got != "issue view 5 --repo o/r --json labels" {
		t.Fatalf("args = %q", got)
	}
}

func TestIssueLabels_AC5_ghの失敗と不正なJSONをエラーにする(t *testing.T) {
	failure := errors.New("gh: not logged in")
	if _, err := newBoardAdapter(&fakeRunner{err: failure}).IssueLabels(context.Background(), "5"); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want the gh error", err)
	}
	if _, err := newBoardAdapter(&fakeRunner{outputs: []string{"not json"}}).IssueLabels(context.Background(), "5"); err == nil {
		t.Fatal("IssueLabels accepted invalid JSON")
	}
}

func TestReportFailure_AC2_要対応ラベルを付けてから段階と理由と人がすることをコメントする(t *testing.T) {
	runner := &fakeRunner{outputs: []string{"", ""}}

	err := newBoardAdapter(runner).ReportFailure(context.Background(), "7", "実装待ち", "no target names internal/x")

	if err != nil {
		t.Fatal(err)
	}
	if got := commandArgs(runner.commands); len(got) != 2 || got[0] != "issue edit 7 --repo o/r --add-label 要対応" || got[1] != "issue comment 7 --repo o/r --body-file -" {
		t.Fatalf("commands = %q", got)
	}
	body := runner.commands[1].Stdin
	for _, part := range []string{"実装待ち", "no target names internal/x", "remove the `要対応` label"} {
		if !strings.Contains(body, part) {
			t.Errorf("comment does not contain %q:\n%s", part, body)
		}
	}
}

func TestReportFailure_AC7_失敗のコメントにマーカーを書かない(t *testing.T) {
	runner := &fakeRunner{outputs: []string{"", ""}}

	err := newBoardAdapter(runner).ReportFailure(context.Background(), "7", "実装待ち", "no target names internal/x")

	if err != nil {
		t.Fatal(err)
	}
	if body := runner.commands[1].Stdin; strings.Contains(body, "<!--") || !strings.HasPrefix(body, "paracell factory stopped this ticket") {
		t.Fatalf("comment carries a marker:\n%s", body)
	}
}

func TestReportFailure_AC5_ラベルに失敗したらコメントせずにエラーを返す(t *testing.T) {
	failure := errors.New("gh: label not found")
	runner := &fakeRunner{err: failure}

	err := newBoardAdapter(runner).ReportFailure(context.Background(), "7", "実装待ち", "rejected")

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "要対応") || len(runner.commands) != 1 {
		t.Fatalf("error = %v after %d commands, want only the failed label", err, len(runner.commands))
	}
}

func TestReportFailure_AC2_コメントの失敗を返す(t *testing.T) {
	failure := errors.New("gh: not logged in")
	runner := &fakeRunner{outputs: []string{""}, callErrs: map[int]error{2: failure}}

	err := newBoardAdapter(runner).ReportFailure(context.Background(), "7", "実装待ち", "rejected")

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "comment on issue 7") {
		t.Fatalf("error = %v, want the comment error", err)
	}
}

func commandArgs(commands []command.Command) []string {
	var args []string
	for _, cmd := range commands {
		args = append(args, strings.Join(cmd.Args, " "))
	}
	return args
}
