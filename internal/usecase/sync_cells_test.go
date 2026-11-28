package usecase

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/domain"
)

// queueWithWaiting returns a Queue whose entries all modify a.go, in order, so
// each waits for the one before.
func queueWithWaiting(t *testing.T, idsAndIssues ...string) domain.Queue {
	t.Helper()
	queue := domain.NewQueue()
	path, err := domain.NewWorkspacePath("a.go")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := domain.NewChangePlan([]domain.WorkspacePath{path}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(idsAndIssues); i += 2 {
		if _, err := queue.Enqueue(idsAndIssues[i], idsAndIssues[i+1], plan, domain.ForkRequest{Template: "feat"}, domain.NewExistingPaths([]domain.WorkspacePath{path})); err != nil {
			t.Fatal(err)
		}
	}
	return queue
}

// newSyncPorts returns ports with Cells 175 and 176 in review, PR #180 on the
// api target of 175 and PR #190 on the target of 176, each started from a
// queue entry that 177 and 178 wait for.
func newSyncPorts(t *testing.T) (*fakePorts, *fakeReview) {
	t.Helper()
	ports, review := newReviewPorts(t)
	second := newUsecaseCellSet(t, [3]string{"cell-2", "176", "feat"})
	ports.cells.Groups = append(ports.cells.Groups, second.Groups...)
	ports.cells.Commanders = append(ports.cells.Commanders, second.Commanders...)
	source, err := domain.NewSource("api", "origin/main", "feat/176")
	if err != nil {
		t.Fatal(err)
	}
	target, err := domain.NewTargetCell("t-176", "group-cell-2", "api", &source, nil)
	if err != nil {
		t.Fatal(err)
	}
	ports.cells.Targets = append(ports.cells.Targets, target)
	ports.cells.Queue = queueWithWaiting(t, "entry-175", "175", "entry-177", "177")
	b, err := domain.NewWorkspacePath("b.go")
	if err != nil {
		t.Fatal(err)
	}
	plan, _ := domain.NewChangePlan([]domain.WorkspacePath{b}, nil)
	for _, entry := range [][2]string{{"entry-176", "176"}, {"entry-178", "178"}} {
		if _, err := ports.cells.Queue.Enqueue(entry[0], entry[1], plan, domain.ForkRequest{Template: "feat"}, domain.NewExistingPaths([]domain.WorkspacePath{b})); err != nil {
			t.Fatal(err)
		}
	}
	ports.cells.Groups[0].QueueEntryID = "entry-175"
	ports.cells.Groups[1].QueueEntryID = "entry-176"
	for i := range ports.cells.Commanders {
		ports.cells.Commanders[i].Progress = domain.InReview
	}
	for _, r := range []struct{ id, group, target, number string }{{"review-1", "group-cell-1", "t-api", "180"}, {"review-2", "group-cell-2", "t-176", "190"}} {
		ref, err := domain.NewPullRequestRef(r.target, r.number)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := domain.NewReview(r.id, r.group, []domain.PullRequestRef{ref})
		if err != nil {
			t.Fatal(err)
		}
		ports.cells.Reviews = append(ports.cells.Reviews, saved)
	}
	return ports, review
}

func newSync(ports *fakePorts, review *fakeReview) SyncCellsUseCase {
	fork := newForkCellUseCase(ports)
	// Skip the IDs of the Cells already in review.
	fork.IDs = &sequenceIDGenerator{next: 100}
	return SyncCellsUseCase{Config: ports, Cells: ports, ReviewFactory: review, Fork: fork}
}

func progressOf(ports *fakePorts, issue string) domain.CellProgress {
	for _, group := range ports.cells.Groups {
		if group.Issue != issue {
			continue
		}
		for _, commander := range ports.cells.Commanders {
			if commander.CellGroupID == group.ID {
				return commander.Progress
			}
		}
	}
	return ""
}

func issuesOf(entries []domain.QueueEntry) []string {
	var issues []string
	for _, entry := range entries {
		issues = append(issues, entry.Issue)
	}
	return issues
}

func TestSyncは全部mergeならmerged全部closeならabandonedにしReviewとエントリを消して後続を開始する(t *testing.T) {
	ports, review := newSyncPorts(t)
	review.reports["180"] = []PullRequestReport{stateReport(domain.PullRequestMerged)}
	review.reports["190"] = []PullRequestReport{stateReport(domain.PullRequestClosed)}

	output, err := newSync(ports, review).Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(output.Merged, []string{"175"}) || !reflect.DeepEqual(output.Abandoned, []string{"176"}) || len(output.Undecided) != 0 || len(output.Failed) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if got := issuesOf(output.Started); !reflect.DeepEqual(got, []string{"177", "178"}) {
		t.Fatalf("started = %#v", got)
	}
	if progressOf(ports, "175") != domain.Merged || progressOf(ports, "176") != domain.Abandoned || len(ports.cells.Reviews) != 0 {
		t.Fatalf("state = %#v", ports.cells)
	}
	if got := issuesOf(ports.cells.Queue.Entries); !reflect.DeepEqual(got, []string{"177", "178"}) {
		t.Fatalf("queue = %#v", got)
	}
	if len(review.calls) != 0 {
		t.Fatalf("sync called the provider beyond reading: %q", review.calls)
	}
}

func TestSyncはopenとApprove済みと混在では何もせず混在を人の判断待ちとして返す(t *testing.T) {
	ports, review := newSyncPorts(t)
	review.reports["180"] = []PullRequestReport{openReport(domain.ApprovalApproved)}
	review.reports["190"] = []PullRequestReport{openReport(domain.ApprovalNone)}
	output, err := newSync(ports, review).Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(output.Merged)+len(output.Abandoned)+len(output.Undecided)+len(output.Started) != 0 {
		t.Fatalf("output = %#v", output)
	}
	for _, call := range review.calls {
		if strings.HasPrefix(call, "merge") {
			t.Fatalf("sync merged an approved PR: %q", review.calls)
		}
	}

	// 175 has two PRs, one merged and one closed.
	ports, review = newSyncPorts(t)
	ref, _ := domain.NewPullRequestRef("t-web", "181")
	ports.cells.Reviews[0].PullRequests = append(ports.cells.Reviews[0].PullRequests, ref)
	review.reports["180"] = []PullRequestReport{stateReport(domain.PullRequestMerged)}
	review.reports["181"] = []PullRequestReport{stateReport(domain.PullRequestClosed)}
	output, err = newSync(ports, review).Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(output.Undecided, []string{"175"}) || len(output.Merged)+len(output.Abandoned)+len(output.Started) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if progressOf(ports, "175") != domain.InReview || len(ports.cells.Reviews) != 2 {
		t.Fatalf("mixed outcome changed the state: %#v", ports.cells)
	}
}

func TestSyncは何度実行しても同じで先に終端にされたCellには何もしない(t *testing.T) {
	ports, review := newSyncPorts(t)
	review.reports["180"] = []PullRequestReport{stateReport(domain.PullRequestMerged)}
	review.reports["190"] = []PullRequestReport{stateReport(domain.PullRequestMerged)}
	// paracell abandon finished 176 before sync, while its PR was merged on GitHub.
	if _, err := (MarkCellAbandonedUseCase{Cells: ports}).Execute(context.Background(), MarkCellAbandonedInput{Cell: "176"}); err != nil {
		t.Fatal(err)
	}
	uc := newSync(ports, review)
	first, err := uc.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Merged, []string{"175"}) || len(first.Abandoned) != 0 || progressOf(ports, "176") != domain.Abandoned {
		t.Fatalf("first = %#v", first)
	}
	cells := copyCellSet(ports.cells)
	second, err := uc.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(second, SyncCellsOutput{}) || !reflect.DeepEqual(ports.cells, cells) {
		t.Fatalf("second sync changed something: %#v", second)
	}

	// A Cell finished by another process between the check and the update is left alone.
	ports, review = newSyncPorts(t)
	review.reports["180"] = []PullRequestReport{stateReport(domain.PullRequestMerged)}
	finished, err := finishReviewed(context.Background(), ports, "group-cell-1", (*domain.CommanderCell).MarkMerged)
	if err != nil || !finished {
		t.Fatalf("finished = %v, err = %v", finished, err)
	}
	finished, err = finishReviewed(context.Background(), ports, "group-cell-1", (*domain.CommanderCell).MarkAbandoned)
	if err != nil || finished || progressOf(ports, "175") != domain.Merged {
		t.Fatalf("finished = %v, err = %v, progress = %s", finished, err, progressOf(ports, "175"))
	}
}

func TestSyncはReview設定がなければPRを見ずにエントリの開始だけを行う(t *testing.T) {
	ports, review := newSyncPorts(t)
	ports.config.ReviewDriverType = domain.NoReview
	review.reports["180"] = []PullRequestReport{stateReport(domain.PullRequestMerged)}
	// Without a provider nothing finishes 175 and 176, so 177 and 178 keep waiting;
	// release 178 by hand to see an entry start.
	if _, err := (MarkCellAbandonedUseCase{Cells: ports}).Execute(context.Background(), MarkCellAbandonedInput{Cell: "176"}); err != nil {
		t.Fatal(err)
	}
	output, err := newSync(ports, review).Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := issuesOf(output.Started); !reflect.DeepEqual(got, []string{"178"}) || len(output.Merged) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if review.polls["180"] != 0 || progressOf(ports, "175") != domain.InReview {
		t.Fatalf("sync read PRs without a provider: polls = %v", review.polls)
	}
}

func TestSyncはPRを取得できないCellがあっても他のCellとエントリの開始を続ける(t *testing.T) {
	ports, review := newSyncPorts(t)
	review.fetchErr = map[string]error{"180": errors.New("rate limited")}
	review.reports["190"] = []PullRequestReport{stateReport(domain.PullRequestMerged)}
	output, err := newSync(ports, review).Execute(context.Background())
	if err == nil || !strings.Contains(err.Error(), "cell 175") || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(output.Merged, []string{"176"}) || !reflect.DeepEqual(issuesOf(output.Started), []string{"178"}) {
		t.Fatalf("output = %#v", output)
	}
	if progressOf(ports, "175") != domain.InReview {
		t.Fatalf("progress = %s", progressOf(ports, "175"))
	}
}
