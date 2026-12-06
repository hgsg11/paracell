package output

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/usecase"
)

const apiWorktree = ".paracell/cells/175/api"

func comments(count int) []review.Event {
	events := make([]review.Event, count)
	for i := range events {
		events[i] = review.Event{Kind: review.EventComment, At: time.Date(2026, 12, 5, 11, 0, i, 0, time.UTC)}
	}
	return events
}

func openResult(handledSince time.Time, pullRequests ...usecase.ReviewedPullRequest) usecase.RequestReviewOutput {
	return usecase.RequestReviewOutput{Cell: "175", Outcome: review.ReviewOpen, HandledSince: handledSince, PullRequests: pullRequests}
}

func TestFormatReviewResult_AC1_PRごとにTarget名とURLとWorktreeと件数を出す(t *testing.T) {
	result := openResult(time.Time{},
		usecase.ReviewedPullRequest{TargetName: "api", Number: "12", URL: "https://github.com/o/api/pull/12", WorktreePath: apiWorktree, NewEvents: []review.Event{{Kind: review.EventReview, Verdict: review.VerdictChangesRequested}}},
		usecase.ReviewedPullRequest{TargetName: "web", Number: "12", URL: "https://github.com/o/web/pull/12", WorktreePath: "/abs/web", NewEvents: comments(2)},
	)

	message := FormatReviewResult(result)

	for _, want := range []string{
		"- api: https://github.com/o/api/pull/12（worktree: $PARACELL_ROOT/" + apiWorktree + "）に新しいレビュー 1 件（Request changes 1）",
		"- web: https://github.com/o/web/pull/12（worktree: /abs/web）に新しいコメント 2 件",
		"gh pr view <URL> --comments",
		"gh api repos/{owner}/{repo}/pulls/{number}/comments",
		"paracell implement",
		"PR にはコメントを書かない",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("message %q does not contain %q", message, want)
		}
	}
}

func TestFormatReviewResult_AC2_新しいイベントのないPRを出さない(t *testing.T) {
	result := openResult(time.Time{},
		usecase.ReviewedPullRequest{TargetName: "api", Number: "180", URL: "https://github.com/o/api/pull/180", WorktreePath: apiWorktree},
		usecase.ReviewedPullRequest{TargetName: "web", Number: "181", URL: "https://github.com/o/web/pull/181", WorktreePath: "/abs/web", NewEvents: comments(1)},
	)

	message := FormatReviewResult(result)

	if strings.Contains(message, "- api") || strings.Contains(message, "/pull/180") {
		t.Fatalf("message %q mentions the PR without new events", message)
	}
	if !strings.Contains(message, "- web: https://github.com/o/web/pull/181（worktree: /abs/web）に新しいコメント 1 件") {
		t.Fatalf("message %q does not describe the PR with new events", message)
	}
}

func TestFormatReviewResult_AC2_どのPRにも新しいイベントがなければ空を返す(t *testing.T) {
	result := openResult(time.Time{}, usecase.ReviewedPullRequest{TargetName: "api", Number: "180", WorktreePath: apiWorktree})

	if message := FormatReviewResult(result); message != "" {
		t.Fatalf("message = %q", message)
	}
	if message := FormatReviewResult(usecase.RequestReviewOutput{}); message != "" {
		t.Fatalf("message without a review provider = %q", message)
	}
}

func TestFormatReviewResult_AC3_HandledUntilの時刻をUTCで出し初回はすべてと出す(t *testing.T) {
	pullRequest := usecase.ReviewedPullRequest{TargetName: "api", Number: "180", WorktreePath: apiWorktree, NewEvents: comments(1)}
	for name, test := range map[string]struct {
		handledSince time.Time
		header       string
	}{
		"first":     {time.Time{}, "新しいレビュー・コメントがある（すべて）\n"},
		"utc":       {time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC), "新しいレビュー・コメントがある（2026-12-05T10:00:00Z より後のもの）\n"},
		"time zone": {time.Date(2026, 12, 5, 19, 0, 0, 0, time.FixedZone("JST", 9*60*60)), "新しいレビュー・コメントがある（2026-12-05T10:00:00Z より後のもの）\n"},
	} {
		t.Run(name, func(t *testing.T) {
			if message := FormatReviewResult(openResult(test.handledSince, pullRequest)); !strings.HasPrefix(message, test.header) {
				t.Fatalf("message = %q", message)
			}
		})
	}
}

func TestFormatReviewResult_AC4_URLが空ならPR番号を出す(t *testing.T) {
	result := openResult(time.Time{}, usecase.ReviewedPullRequest{TargetName: "api", Number: "180", WorktreePath: apiWorktree, NewEvents: []review.Event{{Kind: review.EventReview, Verdict: review.VerdictCommented}}})

	if message := FormatReviewResult(result); !strings.Contains(message, "- api: PR #180（worktree: $PARACELL_ROOT/"+apiWorktree+"）に新しいレビュー 1 件（Comment 1）") {
		t.Fatalf("message = %q", message)
	}
}

func TestFormatReviewResultはレビューの終わり方ごとに次の行動を出す(t *testing.T) {
	pullRequests := []usecase.ReviewedPullRequest{{Number: "180", NewEvents: comments(1)}, {Number: "181"}}
	for name, test := range map[string]struct {
		result usecase.RequestReviewOutput
		want   []string
	}{
		"ended":    {usecase.RequestReviewOutput{Cell: "175", Ended: true}, []string{"レビューは終わった"}},
		"merged":   {usecase.RequestReviewOutput{Cell: "175", Outcome: review.ReviewMerged, PullRequests: pullRequests}, []string{"PR #180, #181 はすべて merge された"}},
		"closed":   {usecase.RequestReviewOutput{Cell: "175", Outcome: review.ReviewClosed, PullRequests: pullRequests}, []string{"実装対象外にした"}},
		"blocked":  {usecase.RequestReviewOutput{Cell: "175", Outcome: review.ReviewClosed, ExclusionBlocked: errors.New("issues 176 modify the files it creates"), PullRequests: pullRequests}, []string{"issues 176", "人の判断を待つ"}},
		"mixed":    {usecase.RequestReviewOutput{Cell: "175", Outcome: review.ReviewMixed, PullRequests: pullRequests}, []string{"paracell merged 175", "paracell abandon 175"}},
		"approved": {usecase.RequestReviewOutput{Cell: "175", Outcome: review.ReviewOpen, Approved: true, PullRequests: pullRequests}, []string{"Approve された", "人の merge 待ち", "paracell merge 175"}},
	} {
		t.Run(name, func(t *testing.T) {
			message := FormatReviewResult(test.result)
			for _, want := range test.want {
				if !strings.Contains(message, want) {
					t.Fatalf("message %q does not contain %q", message, want)
				}
			}
		})
	}
}

func TestReviewProgressはPRを開いたこととpushしたことと待っていることを書く(t *testing.T) {
	var lines []string
	progress := ReviewProgress{Write: func(line string) { lines = append(lines, line) }}

	progress.PullRequestOpened("api", "180")
	progress.PullRequestsPushed([]review.PullRequestRef{{TargetCellID: "t-api", Number: "180"}, {TargetCellID: "t-web", Number: "181"}})
	progress.ReviewWaiting()

	if want := []string{"PR #180 を開いた (api)", "PR #180, #181 に push した", "レビューを待っている"}; strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("lines = %q", lines)
	}
}
