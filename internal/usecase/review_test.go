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
	changes  map[string]review.WorktreeChanges
	reports  map[string][]PullRequestReport
	polls    map[string]int
	next     int
	calls    []string
	mergeErr error
	// fetchErr fails PullRequest for the listed numbers.
	fetchErr map[string]error
}

func newFakeReview() *fakeReview {
	return &fakeReview{changes: map[string]review.WorktreeChanges{}, reports: map[string][]PullRequestReport{}, polls: map[string]int{}, next: 180}
}

func (f *fakeReview) Review(driver template.ReviewDriverType) (ReviewPort, error) {
	if driver != template.GitHubReview {
		return nil, errors.New("unexpected driver " + string(driver))
	}
	return f, nil
}

func (f *fakeReview) InspectSource(_ context.Context, source cell.SourceResource) (review.WorktreeChanges, error) {
	change := f.changes[source.WorktreePath]
	change.WorktreePath = source.WorktreePath
	return change, nil
}

type fakeReviewProgress struct {
	lines []string
}

func (p *fakeReviewProgress) PullRequestOpened(targetName string, number string) {
	p.lines = append(p.lines, "opened "+number+" "+targetName)
}

func (p *fakeReviewProgress) PullRequestsPushed(pullRequests []review.PullRequestRef) {
	p.lines = append(p.lines, "pushed")
}

func (p *fakeReviewProgress) ReviewWaiting() {
	p.lines = append(p.lines, "waiting")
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

func openReport(approval review.PullRequestApproval, events ...review.Event) PullRequestReport {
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
		Config: ports, Cells: ports, ReviewFactory: reviewer, IDs: &sequenceIDGenerator{}, Progress: &fakeReviewProgress{},
		Sleep: func(context.Context) error {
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
	reviewer.changes[apiWorktree] = review.WorktreeChanges{Committed: true}
	at := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalNone), openReport(review.ApprovalChangesRequested, review.Event{Kind: review.EventReview, Verdict: review.VerdictChangesRequested, At: at})}
	uc, _ := newRequestReview(ports, reviewer)

	result, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("feat: x"), Body: ptr("body")})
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
	if result.Outcome != review.ReviewOpen || !result.HandledSince.IsZero() || len(result.PullRequests) != 1 {
		t.Fatalf("result = %#v", result)
	}
	if got := result.PullRequests[0]; got.TargetName != "api" || got.Number != "180" || got.WorktreePath != apiWorktree || len(got.NewEvents) != 1 || got.NewEvents[0].Verdict != review.VerdictChangesRequested {
		t.Fatalf("pull request = %#v", got)
	}
}

func TestRequestReviewは同じイベントを二度届けず直している間に来たものはすぐ返す(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	reviewer.changes[apiWorktree] = review.WorktreeChanges{Committed: true}
	first := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	second := first.Add(time.Hour)
	comment := func(at time.Time) review.Event { return review.Event{Kind: review.EventComment, At: at} }
	reviewer.reports["180"] = []PullRequestReport{
		openReport(review.ApprovalNone, comment(first)),
		openReport(review.ApprovalNone, comment(first), comment(second)),
	}
	uc, sleeps := newRequestReview(ports, reviewer)
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err != nil {
		t.Fatal(err)
	}
	ports.setTicketStatus(t, "175", ticket.Implementing)
	result, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175"})
	if err != nil {
		t.Fatal(err)
	}
	if *sleeps != 0 {
		t.Fatalf("the second review waited %d times instead of returning at once", *sleeps)
	}
	if !result.HandledSince.Equal(first) || len(result.PullRequests[0].NewEvents) != 1 || !result.PullRequests[0].NewEvents[0].At.Equal(second) || !ports.cells.Reviews[0].HandledUntil.Equal(second) {
		t.Fatalf("result = %#v, review = %#v", result, ports.cells.Reviews[0])
	}
	if status := statusOf(t, ports, "175"); status != ticket.InReview {
		t.Fatalf("status = %s", status)
	}
	reviewer.reports["180"] = append(reviewer.reports["180"], openReport(review.ApprovalNone, comment(first), comment(second)), stateReport(review.PullRequestMerged))
	result, err = uc.Execute(context.Background(), RequestReviewInput{Cell: "175"})
	if err != nil {
		t.Fatal(err)
	}
	if *sleeps != 1 || result.Outcome != review.ReviewMerged {
		t.Fatalf("sleeps = %d, result = %#v", *sleeps, result)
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
	reviewer.changes[webWorktree] = review.WorktreeChanges{Committed: true, Uncommitted: true}
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("uncommitted: %v", err)
	}
	if len(reviewer.calls) != 0 || len(ports.cells.Reviews) != 0 || statusOf(t, ports, "175") != ticket.Implementing {
		t.Fatalf("calls = %q, state = %#v", reviewer.calls, ports.cells)
	}
	reviewer.changes[webWorktree] = review.WorktreeChanges{Committed: true}
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalNone, review.Event{Kind: review.EventComment, At: time.Now()})}
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err == nil || !strings.Contains(err.Error(), "without --title") {
		t.Fatalf("second review with title: %v", err)
	}
	reviewer.changes[webWorktree] = review.WorktreeChanges{Uncommitted: true}
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175"}); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("second review with uncommitted changes: %v", err)
	}
}

func TestRequestReviewは全部Approveされてもmergeせず人のmerge待ちを返す(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	reviewer.changes[apiWorktree] = review.WorktreeChanges{Committed: true}
	reviewer.changes[webWorktree] = review.WorktreeChanges{Committed: true}
	at := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalApproved)}
	reviewer.reports["181"] = []PullRequestReport{openReport(review.ApprovalNone), openReport(review.ApprovalApproved, review.Event{Kind: review.EventReview, Verdict: review.VerdictApproved, At: at})}
	uc, sleeps := newRequestReview(ports, reviewer)

	result, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")})
	if err != nil {
		t.Fatal(err)
	}
	if *sleeps != 1 || !result.Approved || result.Cell != "175" {
		t.Fatalf("sleeps = %d, result = %#v", *sleeps, result)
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
			reviewer.changes[apiWorktree] = review.WorktreeChanges{Committed: true}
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
	reviewer.changes[apiWorktree] = review.WorktreeChanges{Committed: true}
	reviewer.changes[webWorktree] = review.WorktreeChanges{Committed: true}
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	reviewer.reports["181"] = []PullRequestReport{stateReport(review.PullRequestClosed)}
	uc, _ := newRequestReview(ports, reviewer)
	result, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")})
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != review.ReviewMixed || result.Cell != "175" {
		t.Fatalf("result = %#v", result)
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
	reviewer.changes[apiWorktree] = review.WorktreeChanges{Committed: true}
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
	reviewer.changes[apiWorktree] = review.WorktreeChanges{Committed: true}
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestClosed)}
	uc, _ := newRequestReview(ports, reviewer)

	result, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")})

	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != review.ReviewClosed || result.ExclusionBlocked == nil || !strings.Contains(result.ExclusionBlocked.Error(), "issues 176") {
		t.Fatalf("result = %#v", result)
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
	result, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175"})
	if err != nil || result.Outcome != "" || result.PullRequests != nil {
		t.Fatalf("result = %#v, err = %v", result, err)
	}
	if statusOf(t, ports, "175") != ticket.InReview || len(reviewer.calls) != 0 || len(ports.cells.Reviews) != 0 {
		t.Fatalf("state = %#v, calls = %q", ports.cells, reviewer.calls)
	}
}

func TestRequestReview_AC1_別レポジトリのPRごとにTarget名とURLとWorktreeと新しいイベントを返す(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	reviewer.changes[apiWorktree] = review.WorktreeChanges{Committed: true}
	reviewer.changes[webWorktree] = review.WorktreeChanges{Committed: true}
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	apiReport := openReport(review.ApprovalChangesRequested, review.Event{Kind: review.EventReview, Verdict: review.VerdictChangesRequested, At: at})
	apiReport.URL = "https://github.com/o/api/pull/180"
	webReport := openReport(review.ApprovalNone, review.Event{Kind: review.EventComment, At: at}, review.Event{Kind: review.EventComment, At: at.Add(time.Minute)})
	webReport.URL = "https://github.com/o/web/pull/181"
	reviewer.reports["180"] = []PullRequestReport{apiReport}
	reviewer.reports["181"] = []PullRequestReport{webReport}
	uc, _ := newRequestReview(ports, reviewer)

	result, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")})

	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		target, number, url, worktree string
		events                        int
	}{
		{"api", "180", "https://github.com/o/api/pull/180", apiWorktree, 1},
		{"web", "181", "https://github.com/o/web/pull/181", webWorktree, 2},
	}
	if len(result.PullRequests) != len(want) {
		t.Fatalf("pull requests = %#v", result.PullRequests)
	}
	for i, w := range want {
		got := result.PullRequests[i]
		if got.TargetName != w.target || got.Number != w.number || got.URL != w.url || got.WorktreePath != w.worktree || len(got.NewEvents) != w.events {
			t.Fatalf("pull request %d = %#v", i, got)
		}
	}
}

func TestRequestReview_AC2_HandledUntilより前のイベントは新しいイベントに含めない(t *testing.T) {
	ports, reviewer := newReviewPorts(t)
	reviewer.changes[apiWorktree] = review.WorktreeChanges{Committed: true}
	reviewer.changes[webWorktree] = review.WorktreeChanges{Committed: true}
	handled := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalNone, review.Event{Kind: review.EventComment, At: handled})}
	reviewer.reports["181"] = []PullRequestReport{openReport(review.ApprovalNone, review.Event{Kind: review.EventComment, At: handled}), openReport(review.ApprovalNone, review.Event{Kind: review.EventComment, At: handled}, review.Event{Kind: review.EventComment, At: handled.Add(time.Second)})}
	uc, _ := newRequestReview(ports, reviewer)
	if _, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175", Title: ptr("t"), Body: ptr("b")}); err != nil {
		t.Fatal(err)
	}
	ports.setTicketStatus(t, "175", ticket.Implementing)

	result, err := uc.Execute(context.Background(), RequestReviewInput{Cell: "175"})

	if err != nil {
		t.Fatal(err)
	}
	if !result.HandledSince.Equal(handled) || len(result.PullRequests[0].NewEvents) != 0 || len(result.PullRequests[1].NewEvents) != 1 {
		t.Fatalf("result = %#v", result)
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
