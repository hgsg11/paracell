package output

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/usecase"
)

func FormatReviewResult(result usecase.RequestReviewOutput) string {
	numbers := reviewedNumbers(result.PullRequests)
	if result.Ended {
		return "レビューは終わった（チケットはマージ済みか実装対象外になった）。これ以上することはない"
	}
	switch result.Outcome {
	case review.ReviewMerged:
		return fmt.Sprintf("PR %s はすべて merge された。チケットをマージ済みにした。これ以上することはない", numbers)
	case review.ReviewClosed:
		if result.ExclusionBlocked != nil {
			return fmt.Sprintf("PR %s はすべて merge されずに close されたが、%v。自動では決めない。人の判断を待つ", numbers, result.ExclusionBlocked)
		}
		return fmt.Sprintf("PR %s はすべて merge されずに close された。チケットを実装対象外にした。これ以上することはない", numbers)
	case review.ReviewMixed:
		return fmt.Sprintf("PR %s の一部が merge され、残りが close された。自動では決めない。人が paracell merged %s か paracell abandon %s を選ぶのを待つ", numbers, result.Cell, result.Cell)
	}
	if result.Approved {
		return fmt.Sprintf("PR %s はすべて Approve された。人の merge 待ち（人が paracell merge %s か GitHub で merge する）。これ以上することはない", numbers, result.Cell)
	}
	var lines []string
	for _, pullRequest := range result.PullRequests {
		if found := formatNewEvents(pullRequest.NewEvents); found != "" {
			lines = append(lines, fmt.Sprintf("- %s: %s（worktree: %s）に%s", pullRequest.TargetName, pullRequestLocation(pullRequest), rootedWorktreePath(pullRequest.WorktreePath), found))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return fmt.Sprintf("新しいレビュー・コメントがある（%s）\n%s\n", formatHandledSince(result.HandledSince), strings.Join(lines, "\n")) +
		"各 worktree で gh pr view <URL> --comments（会話とレビュー本文）と gh api repos/{owner}/{repo}/pulls/{number}/comments（行コメント）を読み、上に示した範囲のものに対応する。直したら paracell implement → 修正 → commit → paracell review。PR にはコメントを書かない（対応内容は commit メッセージに書く）"
}

func formatNewEvents(events []review.Event) string {
	reviews, comments := 0, 0
	verdicts := map[review.Verdict]int{}
	for _, event := range events {
		if event.Kind == review.EventReview {
			reviews++
			verdicts[event.Verdict]++
		} else {
			comments++
		}
	}
	var found []string
	if reviews > 0 {
		found = append(found, fmt.Sprintf("新しいレビュー %d 件（%s）", reviews, formatVerdicts(verdicts)))
	}
	if comments > 0 {
		found = append(found, fmt.Sprintf("新しいコメント %d 件", comments))
	}
	return strings.Join(found, "と")
}

func formatVerdicts(verdicts map[review.Verdict]int) string {
	var parts []string
	for _, verdict := range []struct {
		value review.Verdict
		label string
	}{{review.VerdictChangesRequested, "Request changes"}, {review.VerdictApproved, "Approve"}, {review.VerdictCommented, "Comment"}} {
		if count := verdicts[verdict.value]; count > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", verdict.label, count))
		}
	}
	return strings.Join(parts, "、")
}

func formatHandledSince(handledSince time.Time) string {
	if handledSince.IsZero() {
		return "すべて"
	}
	return handledSince.UTC().Format(time.RFC3339) + " より後のもの"
}

func pullRequestLocation(pullRequest usecase.ReviewedPullRequest) string {
	if pullRequest.URL == "" {
		return "PR #" + pullRequest.Number
	}
	return pullRequest.URL
}

func rootedWorktreePath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return "$PARACELL_ROOT/" + path
}

func reviewedNumbers(pullRequests []usecase.ReviewedPullRequest) string {
	numbers := make([]string, 0, len(pullRequests))
	for _, pullRequest := range pullRequests {
		numbers = append(numbers, "#"+pullRequest.Number)
	}
	return strings.Join(numbers, ", ")
}

type ReviewProgress struct {
	Write func(line string)
}

func (p ReviewProgress) PullRequestOpened(targetName string, number string) {
	p.Write(fmt.Sprintf("PR #%s を開いた (%s)", number, targetName))
}

func (p ReviewProgress) PullRequestsPushed(pullRequests []review.PullRequestRef) {
	numbers := make([]string, 0, len(pullRequests))
	for _, pullRequest := range pullRequests {
		numbers = append(numbers, "#"+pullRequest.Number)
	}
	p.Write(fmt.Sprintf("PR %s に push した", strings.Join(numbers, ", ")))
}

func (p ReviewProgress) ReviewWaiting() {
	p.Write("レビューを待っている")
}
