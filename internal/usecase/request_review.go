package usecase

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

// DefaultReviewPollInterval is how often a waiting review asks the provider.
const DefaultReviewPollInterval = 45 * time.Second

type RequestReviewInput struct {
	Cell string
	// Title and Body are required by the first request, which opens the pull
	// requests, and rejected by every later one.
	Title *string
	Body  *string
}

// RequestReviewUseCase hands the committed work of a Cell to review and waits
// until the agent has something to do or the review ends. Without a review
// provider it only marks the Cell in review.
type RequestReviewUseCase struct {
	Config        ConfigPort
	Cells         CellPort
	ReviewFactory ReviewProviderFactory
	IDs           IDGenerator
	// Interval is the time between two polls; zero means DefaultReviewPollInterval.
	Interval time.Duration
	// Sleep waits between two polls; nil waits on a timer.
	Sleep func(ctx context.Context, d time.Duration) error
	// Report receives progress lines while the review starts; nil drops them.
	Report func(line string)
}

func (u RequestReviewUseCase) Execute(ctx context.Context, input RequestReviewInput) (string, error) {
	templates, err := u.Config.Load(ctx)
	if err != nil {
		return "", err
	}
	if !templates.ReviewDriverType.Enabled() {
		_, err := (MarkCellInReviewUseCase{Cells: u.Cells}).Execute(ctx, MarkCellInReviewInput{Cell: input.Cell})
		return "", err
	}
	port, err := u.ReviewFactory.Review(templates.ReviewDriverType)
	if err != nil {
		return "", err
	}
	set, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return "", err
	}
	_, group, err := set.resolve(input.Cell)
	if err != nil {
		return "", err
	}
	current, err := set.groupTicket(group)
	if err != nil {
		return "", err
	}
	if current.Status.IsTerminal() {
		return "", fmt.Errorf("cell %s is already %s", group.Name().Value, current.Status)
	}
	sources := reviewSources(group, set.Targets)
	changes, err := inspectSources(ctx, port, sources)
	if err != nil {
		return "", err
	}
	if existing, ok := set.review(current.ID); ok {
		if input.Title != nil || input.Body != nil {
			return "", errors.New("the pull requests are already open: run paracell review without --title and --body-file")
		}
		if err := u.pushReview(ctx, port, existing, sources); err != nil {
			return "", err
		}
	} else {
		if input.Title == nil || input.Body == nil {
			return "", errors.New("the first paracell review requires --title and --body-file")
		}
		if err := u.openReview(ctx, port, group, current.ID, sources, changes, *input.Title, *input.Body); err != nil {
			return "", err
		}
	}
	if current.Status == ticket.Implementing {
		if _, err := changeCellTicket(ctx, u.Cells, group.ID, reviewTicket); err != nil {
			return "", err
		}
	}
	return u.wait(ctx, port, current.ID)
}

// inspectSources fails when any worktree has uncommitted changes, and returns
// what each worktree holds otherwise.
func inspectSources(ctx context.Context, port ReviewPort, sources []reviewSource) ([]SourceChanges, error) {
	changes := make([]SourceChanges, 0, len(sources))
	var dirty []string
	for _, source := range sources {
		change, err := port.InspectSource(ctx, source.Resource)
		if err != nil {
			return nil, fmt.Errorf("inspect %s: %w", source.Resource.WorktreePath, err)
		}
		if change.Uncommitted {
			dirty = append(dirty, source.Resource.WorktreePath)
		}
		changes = append(changes, change)
	}
	if len(dirty) > 0 {
		return nil, fmt.Errorf("commit the changes first; uncommitted changes in %s", strings.Join(dirty, ", "))
	}
	return changes, nil
}

func (u RequestReviewUseCase) openReview(ctx context.Context, port ReviewPort, group cell.CellGroup, ticketID string, sources []reviewSource, changes []SourceChanges, title string, body string) error {
	var refs []review.PullRequestRef
	for i, source := range sources {
		if !changes[i].Committed {
			continue
		}
		if err := port.Push(ctx, source.Resource); err != nil {
			return fmt.Errorf("push %s: %w", source.Resource.WorktreePath, err)
		}
		number, err := port.OpenPullRequest(ctx, source.Resource, group.Issue, title, body)
		if err != nil {
			return fmt.Errorf("open pull request for %s: %w", source.Resource.WorktreePath, err)
		}
		u.report(fmt.Sprintf("PR #%s を開いた (%s)", number, source.TargetName))
		ref, err := review.NewPullRequestRef(source.TargetCellID, number)
		if err != nil {
			return err
		}
		refs = append(refs, ref)
	}
	if len(refs) == 0 {
		return errors.New("no target has commits to review")
	}
	created, err := review.NewReview(u.IDs.NewID(), ticketID, refs)
	if err != nil {
		return err
	}
	return u.Cells.UpdateCells(ctx, func(set CellSet) (CellSet, error) {
		if _, exists := set.review(ticketID); exists {
			return CellSet{}, fmt.Errorf("cell %s already has a review", group.Name().Value)
		}
		set.Reviews = append(set.Reviews, created)
		return set, nil
	})
}

// pushReview pushes the worktree of every pull request of the Review.
func (u RequestReviewUseCase) pushReview(ctx context.Context, port ReviewPort, r review.Review, sources []reviewSource) error {
	pullRequests, err := pullRequestSources(r, sources)
	if err != nil {
		return err
	}
	for _, pullRequest := range pullRequests {
		if err := port.Push(ctx, pullRequest.Resource); err != nil {
			return fmt.Errorf("push %s: %w", pullRequest.Resource.WorktreePath, err)
		}
	}
	u.report(fmt.Sprintf("PR %s に push した", formatPullRequestNumbers(pullRequests)))
	return nil
}

func (u RequestReviewUseCase) wait(ctx context.Context, port ReviewPort, ticketID string) (string, error) {
	u.report("レビューを待っている")
	for {
		message, done, err := u.poll(ctx, port, ticketID)
		if err != nil || done {
			return message, err
		}
		if err := u.sleep(ctx); err != nil {
			return "", err
		}
	}
}

func (u RequestReviewUseCase) poll(ctx context.Context, port ReviewPort, ticketID string) (string, bool, error) {
	set, err := u.Cells.LoadCells(ctx)
	if err != nil {
		return "", true, err
	}
	group, ok := set.ticketGroup(ticketID)
	if !ok {
		return "", true, fmt.Errorf("cell of ticket %q: %w", ticketID, domain.ErrNotFound)
	}
	rev, ok := set.review(ticketID)
	if !ok {
		return "レビューは終わった（チケットはマージ済みか実装対象外になった）。これ以上することはない", true, nil
	}
	pullRequests, err := pullRequestSources(rev, reviewSources(group, set.Targets))
	if err != nil {
		return "", true, err
	}
	reports, err := fetchPullRequests(ctx, port, pullRequests)
	if err != nil {
		return "", true, err
	}
	statuses := pullRequestStatuses(reports)
	name := group.Name().Value
	switch review.DecideReviewOutcome(statuses) {
	case review.ReviewMerged:
		return u.finish(ctx, group.ID, mergeTicket, fmt.Sprintf("PR %s はすべて merge された。チケットをマージ済みにした。これ以上することはない", formatPullRequestNumbers(pullRequests)))
	case review.ReviewClosed:
		message, done, err := u.finish(ctx, group.ID, excludeTicket, fmt.Sprintf("PR %s はすべて merge されずに close された。チケットを実装対象外にした。これ以上することはない", formatPullRequestNumbers(pullRequests)))
		if errors.Is(err, plan.ErrHasDependents) {
			return fmt.Sprintf("PR %s はすべて merge されずに close されたが、%v。自動では決めない。人の判断を待つ", formatPullRequestNumbers(pullRequests), err), true, nil
		}
		return message, done, err
	case review.ReviewMixed:
		return fmt.Sprintf("PR %s の一部が merge され、残りが close された。自動では決めない。人が paracell merged %s か paracell abandon %s を選ぶのを待つ", formatPullRequestNumbers(pullRequests), name, name), true, nil
	}
	approved := review.IsReviewApproved(statuses)
	summary, latest := summarizeEvents(rev, pullRequests, reports)
	if summary == "" && !approved {
		return "", false, nil
	}
	if summary != "" {
		if err := u.acknowledge(ctx, rev.ID, latest); err != nil {
			return "", true, err
		}
	}
	if approved {
		return fmt.Sprintf("PR %s はすべて Approve された。人の merge 待ち（人が paracell merge %s か GitHub で merge する）。これ以上することはない", formatPullRequestNumbers(pullRequests), name), true, nil
	}
	return summary + "\n各 worktree で gh pr view <URL> --comments（会話とレビュー本文）と gh api repos/{owner}/{repo}/pulls/{number}/comments（行コメント）を読み、上に示した範囲のものに対応する。直したら paracell implement → 修正 → commit → paracell review。PR にはコメントを書かない（対応内容は commit メッセージに書く）", true, nil
}

func (u RequestReviewUseCase) finish(ctx context.Context, groupID string, step ticketStep, message string) (string, bool, error) {
	if _, err := changeCellTicket(ctx, u.Cells, groupID, step); err != nil {
		return "", true, err
	}
	return message, true, nil
}

// acknowledge advances HandledUntil of the Review to until.
func (u RequestReviewUseCase) acknowledge(ctx context.Context, reviewID string, until time.Time) error {
	return u.Cells.UpdateCells(ctx, func(set CellSet) (CellSet, error) {
		for _, r := range set.Reviews {
			if r.ID != reviewID {
				continue
			}
			if err := r.Acknowledge(until); err != nil {
				return CellSet{}, err
			}
			if err := set.replaceReview(r); err != nil {
				return CellSet{}, err
			}
			return set, nil
		}
		return CellSet{}, fmt.Errorf("review %q: %w", reviewID, domain.ErrNotFound)
	})
}

func summarizeEvents(r review.Review, pullRequests []pullRequestSource, reports []PullRequestReport) (string, time.Time) {
	var lines []string
	latest := r.HandledUntil
	for i, report := range reports {
		reviews, comments := 0, 0
		verdicts := map[ReviewVerdict]int{}
		for _, event := range report.Events {
			if !event.At.After(r.HandledUntil) {
				continue
			}
			if event.At.After(latest) {
				latest = event.At
			}
			if event.Kind == ReviewEventReview {
				reviews++
				verdicts[event.Verdict]++
			} else {
				comments++
			}
		}
		if reviews+comments == 0 {
			continue
		}
		var found []string
		if reviews > 0 {
			found = append(found, fmt.Sprintf("新しいレビュー %d 件（%s）", reviews, formatVerdicts(verdicts)))
		}
		if comments > 0 {
			found = append(found, fmt.Sprintf("新しいコメント %d 件", comments))
		}
		pullRequest := pullRequests[i]
		lines = append(lines, fmt.Sprintf("- %s: %s（worktree: %s）に%s", pullRequest.TargetName, pullRequestLocation(pullRequest.Number, report.URL), rootedWorktreePath(pullRequest.Resource.WorktreePath), strings.Join(found, "と")))
	}
	if len(lines) == 0 {
		return "", latest
	}
	return fmt.Sprintf("新しいレビュー・コメントがある（%s）\n%s", formatHandledSince(r.HandledUntil), strings.Join(lines, "\n")), latest
}

func formatHandledSince(handledUntil time.Time) string {
	if handledUntil.IsZero() {
		return "すべて"
	}
	return handledUntil.UTC().Format(time.RFC3339) + " より後のもの"
}

func pullRequestLocation(number string, url string) string {
	if url == "" {
		return "PR #" + number
	}
	return url
}

func rootedWorktreePath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return "$PARACELL_ROOT/" + path
}

func formatVerdicts(verdicts map[ReviewVerdict]int) string {
	var parts []string
	for _, verdict := range []struct {
		value ReviewVerdict
		label string
	}{{VerdictChangesRequested, "Request changes"}, {VerdictApproved, "Approve"}, {VerdictCommented, "Comment"}} {
		if count := verdicts[verdict.value]; count > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", verdict.label, count))
		}
	}
	return strings.Join(parts, "、")
}

func (u RequestReviewUseCase) sleep(ctx context.Context) error {
	interval := u.Interval
	if interval <= 0 {
		interval = DefaultReviewPollInterval
	}
	if u.Sleep != nil {
		return u.Sleep(ctx, interval)
	}
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (u RequestReviewUseCase) report(line string) {
	if u.Report != nil {
		u.Report(line)
	}
}
