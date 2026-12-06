package usecase

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/template"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

// fakeReview is a review provider whose pull requests are scripted per poll.
type fakeReview struct {
	changes  map[string]SourceChanges
	reports  map[string][]PullRequestReport
	polls    map[string]int
	next     int
	calls    []string
	mergeErr error
	// fetchErr fails PullRequest for the listed numbers.
	fetchErr map[string]error
}

func newFakeReview() *fakeReview {
	return &fakeReview{changes: map[string]SourceChanges{}, reports: map[string][]PullRequestReport{}, polls: map[string]int{}, next: 180}
}

func (f *fakeReview) Review(driver template.ReviewDriverType) (ReviewPort, error) {
	if driver != template.GitHubReview {
		return nil, errors.New("unexpected driver " + string(driver))
	}
	return f, nil
}

func (f *fakeReview) InspectSource(_ context.Context, source cell.SourceResource) (SourceChanges, error) {
	return f.changes[source.WorktreePath], nil
}

func (f *fakeReview) Push(_ context.Context, source cell.SourceResource) error {
	f.calls = append(f.calls, "push "+source.WorktreePath)
	return nil
}

func (f *fakeReview) OpenPullRequest(_ context.Context, source cell.SourceResource, issue string, title string, body string) (string, error) {
	number := strconv.Itoa(f.next)
	f.next++
	f.calls = append(f.calls, "open "+source.WorktreePath+" "+issue+" "+title+" "+body)
	return number, nil
}

// PullRequest returns the scripted report of the current poll, and keeps
// returning the last one once the script runs out.
func (f *fakeReview) PullRequest(_ context.Context, _ cell.SourceResource, number string) (PullRequestReport, error) {
	if err := f.fetchErr[number]; err != nil {
		return PullRequestReport{}, err
	}
	script := f.reports[number]
	if len(script) == 0 {
		return PullRequestReport{Status: review.PullRequestStatus{State: review.PullRequestOpen, Approval: review.ApprovalNone}}, nil
	}
	i := min(f.polls[number], len(script)-1)
	f.polls[number]++
	return script[i], nil
}

func (f *fakeReview) MergePullRequest(_ context.Context, _ cell.SourceResource, number string, method MergeMethod) error {
	f.calls = append(f.calls, "merge "+number+" "+string(method))
	return f.mergeErr
}

func openReport(approval review.PullRequestApproval, events ...ReviewEvent) PullRequestReport {
	return PullRequestReport{Status: review.PullRequestStatus{State: review.PullRequestOpen, Approval: approval}, Events: events}
}

func stateReport(state review.PullRequestState) PullRequestReport {
	return PullRequestReport{Status: review.PullRequestStatus{State: state, Approval: review.ApprovalNone}}
}

// newReviewPorts returns ports with one Cell "175" that has two targets with
// their own worktrees, api and web, and a review provider.
func newReviewPorts(t *testing.T) (*fakePorts, *fakeReview) {
	t.Helper()
	ports := newFakePorts()
	ports.config.ReviewDriverType = template.GitHubReview
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "175", "feat"})
	for _, target := range []struct{ id, name, path string }{{"t-api", "api", "api"}, {"t-web", "web", "web"}} {
		source, err := cell.NewSource(target.path, "origin/main", "feat/175")
		if err != nil {
			t.Fatal(err)
		}
		targetCell, err := cell.NewTargetCell(target.id, "group-cell-1", target.name, &source, nil)
		if err != nil {
			t.Fatal(err)
		}
		ports.cells.Targets = append(ports.cells.Targets, targetCell)
	}
	return ports, newFakeReview()
}

func newRequestReview(ports *fakePorts, reviewer *fakeReview) (RequestReviewUseCase, *int) {
	sleeps := 0
	return RequestReviewUseCase{
		Config: ports, Cells: ports, ReviewFactory: reviewer, IDs: &sequenceIDGenerator{},
		Sleep: func(context.Context, time.Duration) error {
			sleeps++
			if sleeps > 20 {
				return errors.New("waited too long")
			}
			return nil
		},
	}, &sleeps
}

func ptr(value string) *string { return &value }

const apiWorktree = ".paracell/cells/175/api"
const webWorktree = ".paracell/cells/175/web"

func TestRequestReviewは変更のあるTargetごとにPRを開きReviewを保存してレビュー中にする(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	reviewer.changes[apiWorktree] = SourceChanges{Committed: true}
	at := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalNone), openReport(review.ApprovalChangesRequested, ReviewEvent{Kind: ReviewEventReview, Verdict: VerdictChangesRequested, At: at})}
	uc, _ := newRequestReview(ports, reviewer)

	message, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("feat: x"), Body: ptr("body")})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"push " + apiWorktree, "open " + apiWorktree + " 175 feat: x body"}; strings.Join(reviewer.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls = %q", reviewer.calls)
	}
	if len(ports.cells.Reviews) != 1 {
		t.Fatalf("reviews = %#v", ports.cells.Reviews)
	}
	saved := ports.cells.Reviews[0]
	if saved.TicketID != "ticket-cell-1" || len(saved.PullRequests) != 1 || saved.PullRequests[0] != (review.PullRequestRef{TargetCellID: "t-api", Number: "180"}) {
		t.Fatalf("review = %#v", saved)
	}
	if !saved.HandledUntil.Equal(at) {
		t.Fatalf("handled until = %s, want %s", saved.HandledUntil, at)
	}
	if status := statusOf(t, ports, "175"); status != ticket.InReview {
		t.Fatalf("status = %s", status)
	}
	for _, want := range []string{"新しいレビュー・コメントがある（すべて）", "- api: PR #180（worktree: $PARACELL_ROOT/" + apiWorktree + "）に新しいレビュー 1 件（Request changes 1）", "paracell implement", "paracell review"} {
		if !strings.Contains(message, want) {
			t.Fatalf("message %q does not contain %q", message, want)
		}
	}
}

func TestRequestReviewは同じイベントを二度届けず直している間に来たものはすぐ返す(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	reviewer.changes[apiWorktree] = SourceChanges{Committed: true}
	first := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	second := first.Add(time.Hour)
	comment := func(at time.Time) ReviewEvent { return ReviewEvent{Kind: ReviewEventComment, At: at} }
	reviewer.reports["180"] = []PullRequestReport{
		openReport(review.ApprovalNone, comment(first)),
		// While the agent was fixing, another comment arrived.
		openReport(review.ApprovalNone, comment(first), comment(second)),
	}
	uc, sleeps := newRequestReview(ports, reviewer)
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err != nil {
		t.Fatal(err)
	}
	ports.setTicketStatus(t, "175", ticket.Implementing)
	message, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175"})
	if err != nil {
		t.Fatal(err)
	}
	if *sleeps != 0 {
		t.Fatalf("the second review waited %d times instead of returning at once", *sleeps)
	}
	if !strings.Contains(message, "（2026-11-23T10:00:00Z より後のもの）") || !strings.Contains(message, "新しいコメント 1 件") || !ports.cells.Reviews[0].HandledUntil.Equal(second) {
		t.Fatalf("message = %q, review = %#v", message, ports.cells.Reviews[0])
	}
	if status := statusOf(t, ports, "175"); status != ticket.InReview {
		t.Fatalf("status = %s", status)
	}
	// Nothing new: the third review waits until the PR is merged on GitHub.
	reviewer.reports["180"] = append(reviewer.reports["180"], openReport(review.ApprovalNone, comment(first), comment(second)), stateReport(review.PullRequestMerged))
	message, err = uc.Execute(context.Background(), RequestReviewInput{Cell: "175"})
	if err != nil {
		t.Fatal(err)
	}
	if *sleeps != 1 || !strings.Contains(message, "merge された") {
		t.Fatalf("sleeps = %d, message = %q", *sleeps, message)
	}
	if status := statusOf(t, ports, "175"); status != ticket.Merged || len(ports.cells.Reviews) != 0 {
		t.Fatalf("status = %s, reviews = %#v", status, ports.cells.Reviews)
	}
	for _, call := range reviewer.calls {
		if strings.HasPrefix(call, "merge") {
			t.Fatalf("a PR merged on GitHub was merged again: %q", reviewer.calls)
		}
	}
}

func TestRequestReviewの引数と未CommitとTargetの検証(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	uc, _ := newRequestReview(ports, reviewer)
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175"}); err == nil || !strings.Contains(err.Error(), "--title") {
		t.Fatalf("first review without title: %v", err)
	}
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err == nil || !strings.Contains(err.Error(), "no target has commits") {
		t.Fatalf("no changes: %v", err)
	}
	reviewer.changes[webWorktree] = SourceChanges{Committed: true, Uncommitted: true}
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("uncommitted: %v", err)
	}
	if len(reviewer.calls) != 0 || len(ports.cells.Reviews) != 0 || statusOf(t, ports, "175") != ticket.Implementing {
		t.Fatalf("calls = %q, state = %#v", reviewer.calls, ports.cells)
	}
	reviewer.changes[webWorktree] = SourceChanges{Committed: true}
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalNone, ReviewEvent{Kind: ReviewEventComment, At: time.Now()})}
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err == nil || !strings.Contains(err.Error(), "without --title") {
		t.Fatalf("second review with title: %v", err)
	}
	reviewer.changes[webWorktree] = SourceChanges{Uncommitted: true}
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175"}); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("second review with uncommitted changes: %v", err)
	}
}

func TestRequestReviewは全部Approveされてもmergeせず人のmerge待ちを返す(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	reviewer.changes[apiWorktree] = SourceChanges{Committed: true}
	reviewer.changes[webWorktree] = SourceChanges{Committed: true}
	at := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalApproved)}
	reviewer.reports["181"] = []PullRequestReport{openReport(review.ApprovalNone), openReport(review.ApprovalApproved, ReviewEvent{Kind: ReviewEventReview, Verdict: VerdictApproved, At: at})}
	uc, sleeps := newRequestReview(ports, reviewer)

	message, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")})
	if err != nil {
		t.Fatal(err)
	}
	if *sleeps != 1 || !strings.Contains(message, "Approve された") || !strings.Contains(message, "人の merge 待ち") || !strings.Contains(message, "paracell merge 175") {
		t.Fatalf("sleeps = %d, message = %q", *sleeps, message)
	}
	for _, call := range reviewer.calls {
		if strings.HasPrefix(call, "merge") {
			t.Fatalf("the waiter merged: %q", reviewer.calls)
		}
	}
	if statusOf(t, ports, "175") != ticket.InReview || len(ports.cells.Reviews) != 1 || !ports.cells.Reviews[0].HandledUntil.Equal(at) {
		t.Fatalf("state = %#v", ports.cells)
	}
}

func TestRequestReviewはmergedやcloseを検知してもforkしない(t *testing.T) {
	for _, state := range []review.PullRequestState{review.PullRequestMerged, review.PullRequestClosed} {
		t.Run(string(state), func(t *testing.T) {
			ports, reviewer := newReviewPorts(t)
			planTicket(t, &ports.cells, "ticket-cell-1", []string{"a.go"}, nil)
			addWaitingTicket(t, &ports.cells, "ticket-176", "176", []string{"a.go"}, nil)
			reviewer.changes[apiWorktree] = SourceChanges{Committed: true}
			reviewer.reports["180"] = []PullRequestReport{stateReport(state)}
			uc, _ := newRequestReview(ports, reviewer)
			if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err != nil {
				t.Fatal(err)
			}
			if !statusOf(t, ports, "175").IsTerminal() || len(ports.cells.Groups) != 1 {
				t.Fatalf("state = %#v", ports.cells)
			}
			if len(ports.cells.QueueEntries) != 1 || ports.cells.QueueEntries[0].TicketID != "ticket-176" || len(ports.cells.Plans.Items) != 1 || statusOf(t, ports, "176") != ticket.Waiting {
				t.Fatalf("queue = %#v, plans = %#v", ports.cells.QueueEntries, ports.cells.Plans)
			}
		})
	}
}

func TestRequestReviewはcloseされたら実装対象外にし混在なら決めずに返す(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	reviewer.changes[apiWorktree] = SourceChanges{Committed: true}
	reviewer.changes[webWorktree] = SourceChanges{Committed: true}
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	reviewer.reports["181"] = []PullRequestReport{stateReport(review.PullRequestClosed)}
	uc, _ := newRequestReview(ports, reviewer)
	message, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message, "paracell merged 175") || !strings.Contains(message, "paracell abandon 175") {
		t.Fatalf("message = %q", message)
	}
	if statusOf(t, ports, "175") != ticket.InReview || len(ports.cells.Reviews) != 1 {
		t.Fatalf("mixed outcome changed the state: %#v", ports.cells)
	}
	outcomes, err := (CheckReviewsUseCase{Config: ports, Cells: ports, ReviewFactory: reviewer}).Execute(context.Background())
	if err != nil || outcomes["175"] != review.ReviewMixed {
		t.Fatalf("outcomes = %v, err = %v", outcomes, err)
	}
	if _, err := (MarkCellMergedUseCase{Cells: ports}).Execute(context.Background(), MarkCellMergedInput{Cell: "175"}); err != nil {
		t.Fatal(err)
	}
	if len(ports.cells.Reviews) != 0 {
		t.Fatalf("reviews = %#v", ports.cells.Reviews)
	}

	ports, reviewer = newReviewPorts(t)
	reviewer.changes[apiWorktree] = SourceChanges{Committed: true}
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestClosed)}
	uc, _ = newRequestReview(ports, reviewer)
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err != nil {
		t.Fatal(err)
	}
	if statusOf(t, ports, "175") != ticket.Excluded || len(ports.cells.Reviews) != 0 {
		t.Fatalf("state = %#v", ports.cells)
	}
}

func TestRequestReviewは全部closeでも依存しているPlanがあれば人の判断待ちとして返し状態を変えない(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	planTicket(t, &ports.cells, "ticket-cell-1", nil, []string{"new.go"})
	addWaitingTicket(t, &ports.cells, "ticket-176", "176", []string{"new.go"}, nil)
	reviewer.changes[apiWorktree] = SourceChanges{Committed: true}
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestClosed)}
	uc, _ := newRequestReview(ports, reviewer)

	message, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")})

	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message, "issues 176") || !strings.Contains(message, "人の判断") {
		t.Fatalf("message = %q", message)
	}
	if statusOf(t, ports, "175") != ticket.InReview || len(ports.cells.Reviews) != 1 {
		t.Fatalf("state = %#v", ports.cells)
	}
	if _, ok := ports.cells.Plans.Plan("ticket-cell-1"); !ok {
		t.Fatal("plan was withdrawn")
	}
}

func TestRequestReviewはReview設定がなければレビュー中にするだけ(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	ports.config.ReviewDriverType = template.NoReview
	uc, _ := newRequestReview(ports, reviewer)
	message, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175"})
	if err != nil || message != "" {
		t.Fatalf("message = %q, err = %v", message, err)
	}
	if statusOf(t, ports, "175") != ticket.InReview || len(reviewer.calls) != 0 || len(ports.cells.Reviews) != 0 {
		t.Fatalf("state = %#v, calls = %q", ports.cells, reviewer.calls)
	}
}

func TestRequestReview_AC1_別レポジトリのPRごとにTarget名とURLとWorktreeと件数を出す(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	reviewer.changes[apiWorktree] = SourceChanges{Committed: true}
	reviewer.changes[webWorktree] = SourceChanges{Committed: true}
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	apiReport := openReport(review.ApprovalChangesRequested, ReviewEvent{Kind: ReviewEventReview, Verdict: VerdictChangesRequested, At: at})
	apiReport.URL = "https://github.com/o/api/pull/180"
	webReport := openReport(review.ApprovalNone, ReviewEvent{Kind: ReviewEventComment, At: at}, ReviewEvent{Kind: ReviewEventComment, At: at.Add(time.Minute)})
	webReport.URL = "https://github.com/o/web/pull/181"
	reviewer.reports["180"] = []PullRequestReport{apiReport}
	reviewer.reports["181"] = []PullRequestReport{webReport}
	uc, _ := newRequestReview(ports, reviewer)

	message, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")})

	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"- api: https://github.com/o/api/pull/180（worktree: $PARACELL_ROOT/" + apiWorktree + "）に新しいレビュー 1 件（Request changes 1）",
		"- web: https://github.com/o/web/pull/181（worktree: $PARACELL_ROOT/" + webWorktree + "）に新しいコメント 2 件",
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

func summaryPullRequests() []pullRequestSource {
	return []pullRequestSource{
		{reviewSource: reviewSource{TargetCellID: "t-api", TargetName: "api", Resource: cell.NewSourceResource("api", apiWorktree, "origin/main", "feat/175")}, Number: "180"},
		{reviewSource: reviewSource{TargetCellID: "t-web", TargetName: "web", Resource: cell.NewSourceResource("web", "/abs/web", "origin/main", "feat/175")}, Number: "181"},
	}
}

func summaryReview(t *testing.T, handledUntil time.Time) review.Review {
	t.Helper()
	r, err := review.NewReview("review-1", "ticket-1", []review.PullRequestRef{{TargetCellID: "t-api", Number: "180"}, {TargetCellID: "t-web", Number: "181"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Acknowledge(handledUntil); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSummarizeEvents_AC2_新しいイベントのないPRを出さない(t *testing.T) {
	handled := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	r := summaryReview(t, handled)
	reports := []PullRequestReport{
		{URL: "https://github.com/o/api/pull/180", Events: []ReviewEvent{{Kind: ReviewEventComment, At: handled}}},
		{URL: "https://github.com/o/web/pull/181", Events: []ReviewEvent{{Kind: ReviewEventComment, At: handled.Add(time.Second)}}},
	}

	summary, _ := summarizeEvents(r, summaryPullRequests(), reports)

	if strings.Contains(summary, "api") || strings.Contains(summary, "/pull/180") {
		t.Fatalf("summary %q mentions the PR without new events", summary)
	}
	if !strings.Contains(summary, "- web: https://github.com/o/web/pull/181（worktree: /abs/web）に新しいコメント 1 件") {
		t.Fatalf("summary %q does not describe the PR with new events", summary)
	}
}

func TestSummarizeEvents_AC2_どのPRにも新しいイベントがなければ空を返す(t *testing.T) {
	handled := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	reports := []PullRequestReport{{Events: []ReviewEvent{{Kind: ReviewEventComment, At: handled}}}, {}}

	summary, latest := summarizeEvents(summaryReview(t, handled), summaryPullRequests(), reports)

	if summary != "" || !latest.Equal(handled) {
		t.Fatalf("summary = %q, latest = %s", summary, latest)
	}
}

func TestSummarizeEvents_AC3_HandledUntilより後のものだと時刻を出す(t *testing.T) {
	handled := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	reports := []PullRequestReport{{Events: []ReviewEvent{{Kind: ReviewEventComment, At: handled.Add(time.Hour)}}}, {}}

	summary, _ := summarizeEvents(summaryReview(t, handled), summaryPullRequests(), reports)

	if !strings.HasPrefix(summary, "新しいレビュー・コメントがある（2026-12-05T10:00:00Z より後のもの）\n") {
		t.Fatalf("summary = %q", summary)
	}
}

func TestSummarizeEvents_AC3_初回のHandledUntilならすべてと出す(t *testing.T) {
	reports := []PullRequestReport{{Events: []ReviewEvent{{Kind: ReviewEventComment, At: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}}}, {}}

	summary, _ := summarizeEvents(summaryReview(t, time.Time{}), summaryPullRequests(), reports)

	if !strings.HasPrefix(summary, "新しいレビュー・コメントがある（すべて）\n") {
		t.Fatalf("summary = %q", summary)
	}
}

func TestSummarizeEvents_AC4_URLが空ならPR番号を出す(t *testing.T) {
	reports := []PullRequestReport{{Events: []ReviewEvent{{Kind: ReviewEventReview, Verdict: VerdictCommented, At: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}}}, {}}

	summary, _ := summarizeEvents(summaryReview(t, time.Time{}), summaryPullRequests(), reports)

	if !strings.Contains(summary, "- api: PR #180（worktree: $PARACELL_ROOT/"+apiWorktree+"）に新しいレビュー 1 件（Comment 1）") {
		t.Fatalf("summary = %q", summary)
	}
}

func TestSummarizeEvents_AC3_別のタイムゾーンのHandledUntilもUTCで出す(t *testing.T) {
	handled := time.Date(2026, 12, 5, 19, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	reports := []PullRequestReport{{Events: []ReviewEvent{{Kind: ReviewEventComment, At: handled.Add(time.Hour)}}}, {}}

	summary, _ := summarizeEvents(summaryReview(t, handled), summaryPullRequests(), reports)

	if !strings.HasPrefix(summary, "新しいレビュー・コメントがある（2026-12-05T10:00:00Z より後のもの）\n") {
		t.Fatalf("summary = %q", summary)
	}
}

func TestMergeCellはmerge済みのPRをmergeせず残りをmergeしてマージ済みにしforkしない(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	planTicket(t, &ports.cells, "ticket-cell-1", []string{"a.go"}, nil)
	addWaitingTicket(t, &ports.cells, "ticket-176", "176", []string{"a.go"}, nil)
	ports.setTicketStatus(t, "175", ticket.InReview)
	ports.cells.Reviews = []review.Review{mustReview(t, "ticket-cell-1", "180", "181")}
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	reviewer.reports["181"] = []PullRequestReport{openReport(review.ApprovalNone)}
	uc := MergeCellUseCase{Config: ports, Cells: ports, ReviewFactory: reviewer}

	merged, err := uc.Execute(context.Background(), MergeCellInput{Cell: "175", Method: MergeSquash})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(reviewer.calls, ",") != "merge 181 squash" {
		t.Fatalf("calls = %q", reviewer.calls)
	}
	if merged.Status != ticket.Merged || statusOf(t, ports, "175") != ticket.Merged || len(ports.cells.Reviews) != 0 {
		t.Fatalf("ticket = %#v, reviews = %#v", merged, ports.cells.Reviews)
	}
	if len(ports.cells.Groups) != 1 || len(ports.cells.QueueEntries) != 1 || len(ports.cells.Plans.Items) != 1 || statusOf(t, ports, "176") != ticket.Waiting {
		t.Fatalf("groups = %#v, entries = %#v, plans = %#v", ports.cells.Groups, ports.cells.QueueEntries, ports.cells.Plans)
	}
	if _, err := uc.Execute(context.Background(), MergeCellInput{Cell: "175"}); !errors.Is(err, ErrNoReview) {
		t.Fatalf("merge without review: %v", err)
	}
}

func TestMergeCellは失敗したら状態を変えない(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	ports.setTicketStatus(t, "175", ticket.InReview)
	ports.cells.Reviews = []review.Review{mustReview(t, "ticket-cell-1", "180")}
	reviewer.mergeErr = errors.New("not mergeable")
	uc := MergeCellUseCase{Config: ports, Cells: ports, ReviewFactory: reviewer}
	if _, err := uc.Execute(context.Background(), MergeCellInput{Cell: "175"}); err == nil {
		t.Fatal("no error")
	}
	if statusOf(t, ports, "175") != ticket.InReview || len(ports.cells.Reviews) != 1 || ports.saves != 0 {
		t.Fatalf("state changed: %#v", ports.cells)
	}
	reviewer.mergeErr = nil
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestClosed)}
	if _, err := uc.Execute(context.Background(), MergeCellInput{Cell: "175"}); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("closed PR: %v", err)
	}
	if len(reviewer.calls) != 1 {
		t.Fatalf("calls = %q", reviewer.calls)
	}
}

func mustReview(t *testing.T, ticketID string, numbers ...string) review.Review {
	t.Helper()
	targets := []string{"t-api", "t-web"}
	var refs []review.PullRequestRef
	for i, number := range numbers {
		refs = append(refs, review.PullRequestRef{TargetCellID: targets[i], Number: number})
	}
	r, err := review.NewReview("review-1", ticketID, refs)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
