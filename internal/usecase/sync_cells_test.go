package usecase

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/template"
)

// queueWithWaiting returns a Queue whose entries all modify a.go, in order, so
// each waits for the one before.
func queueWithWaiting(t *testing.T, idsAndIssues ...string) queue.Queue {
	t.Helper()
	q := queue.NewQueue()
	path, err := queue.NewWorkspacePath("a.go")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := queue.NewChangePlan([]queue.WorkspacePath{path}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(idsAndIssues); i += 2 {
		if _, err := q.Enqueue(idsAndIssues[i], idsAndIssues[i+1], cell.CellNameOf, plan, queue.ForkRequest{Template: "feat"}, queue.NewExistingPaths([]queue.WorkspacePath{path})); err != nil {
			t.Fatal(err)
		}
	}
	return q
}

// newSyncPorts returns ports with Cells 175 and 176 in review, PR #180 on the
// api target of 175 and PR #190 on the target of 176, each started from a
// queue entry that 177 and 178 wait for.
func newSyncPorts(t *testing.T) (*fakePorts, *fakeReview) {
	t.Helper()
	ports, reviewer := newReviewPorts(t)
	second := newUsecaseCellSet(t, [3]string{"cell-2", "176", "feat"})
	ports.cells.Groups = append(ports.cells.Groups, second.Groups...)
	ports.cells.Commanders = append(ports.cells.Commanders, second.Commanders...)
	source, err := cell.NewSource("api", "origin/main", "feat/176")
	if err != nil {
		t.Fatal(err)
	}
	target, err := cell.NewTargetCell("t-176", "group-cell-2", "api", &source, nil)
	if err != nil {
		t.Fatal(err)
	}
	ports.cells.Targets = append(ports.cells.Targets, target)
	ports.cells.Queue = queueWithWaiting(t, "entry-175", "175", "entry-177", "177")
	b, err := queue.NewWorkspacePath("b.go")
	if err != nil {
		t.Fatal(err)
	}
	plan, _ := queue.NewChangePlan([]queue.WorkspacePath{b}, nil)
	for _, entry := range [][2]string{{"entry-176", "176"}, {"entry-178", "178"}} {
		if _, err := ports.cells.Queue.Enqueue(entry[0], entry[1], cell.CellNameOf, plan, queue.ForkRequest{Template: "feat"}, queue.NewExistingPaths([]queue.WorkspacePath{b})); err != nil {
			t.Fatal(err)
		}
	}
	ports.cells.Groups[0].QueueEntryID = "entry-175"
	ports.cells.Groups[1].QueueEntryID = "entry-176"
	for i := range ports.cells.Commanders {
		ports.cells.Commanders[i].Progress = cell.InReview
	}
	for _, r := range []struct{ id, group, target, number string }{{"review-1", "group-cell-1", "t-api", "180"}, {"review-2", "group-cell-2", "t-176", "190"}} {
		ref, err := review.NewPullRequestRef(r.target, r.number)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := review.NewReview(r.id, r.group, []review.PullRequestRef{ref})
		if err != nil {
			t.Fatal(err)
		}
		ports.cells.Reviews = append(ports.cells.Reviews, saved)
	}
	return ports, reviewer
}

func newSync(ports *fakePorts, reviewer *fakeReview) SyncCellsUseCase {
	fork := newForkCellUseCase(ports)
	// Skip the IDs of the Cells already in review.
	fork.IDs = &sequenceIDGenerator{next: 100}
	return SyncCellsUseCase{Config: ports, Cells: ports, ReviewFactory: reviewer, Clean: newCleanCellUseCase(ports), Fork: fork}
}

func progressOf(ports *fakePorts, issue string) cell.CellProgress {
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

func issuesOf(entries []queue.QueueEntry) []string {
	var issues []string
	for _, entry := range entries {
		issues = append(issues, entry.Issue)
	}
	return issues
}

func TestSyncは全部mergeならmerged全部closeならabandonedにしReviewとエントリを消して後続を開始する(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestClosed)}

	output, err := newSync(ports, reviewer).Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(output.Merged, []string{"175"}) || !reflect.DeepEqual(output.Abandoned, []string{"176"}) || len(output.Undecided) != 0 || len(output.Failed) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if got := issuesOf(output.Started); !reflect.DeepEqual(got, []string{"177", "178"}) {
		t.Fatalf("started = %#v", got)
	}
	// 175 is merged and then cleaned, so it leaves the state.
	if !reflect.DeepEqual(output.Cleaned, []string{"175"}) || progressOf(ports, "175") != "" || progressOf(ports, "176") != cell.Abandoned || len(ports.cells.Reviews) != 0 {
		t.Fatalf("output = %#v, state = %#v", output, ports.cells)
	}
	if got := issuesOf(ports.cells.Queue.Entries); !reflect.DeepEqual(got, []string{"177", "178"}) {
		t.Fatalf("queue = %#v", got)
	}
	if len(reviewer.calls) != 0 {
		t.Fatalf("sync called the provider beyond reading: %q", reviewer.calls)
	}
}

func TestSyncはopenとApprove済みと混在では何もせず混在を人の判断待ちとして返す(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalApproved)}
	reviewer.reports["190"] = []PullRequestReport{openReport(review.ApprovalNone)}
	output, err := newSync(ports, reviewer).Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(output.Merged)+len(output.Abandoned)+len(output.Undecided)+len(output.Started) != 0 {
		t.Fatalf("output = %#v", output)
	}
	for _, call := range reviewer.calls {
		if strings.HasPrefix(call, "merge") {
			t.Fatalf("sync merged an approved PR: %q", reviewer.calls)
		}
	}

	// 175 has two PRs, one merged and one closed.
	ports, reviewer = newSyncPorts(t)
	ref, _ := review.NewPullRequestRef("t-web", "181")
	ports.cells.Reviews[0].PullRequests = append(ports.cells.Reviews[0].PullRequests, ref)
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	reviewer.reports["181"] = []PullRequestReport{stateReport(review.PullRequestClosed)}
	output, err = newSync(ports, reviewer).Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(output.Undecided, []string{"175"}) || len(output.Merged)+len(output.Abandoned)+len(output.Started) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if progressOf(ports, "175") != cell.InReview || len(ports.cells.Reviews) != 2 {
		t.Fatalf("mixed outcome changed the state: %#v", ports.cells)
	}
}

func TestSyncは何度実行しても同じで先に終端にされたCellには何もしない(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	// paracell abandon finished 176 before sync, while its PR was merged on GitHub.
	if _, err := (MarkCellAbandonedUseCase{Cells: ports}).Execute(context.Background(), MarkCellAbandonedInput{Cell: "176"}); err != nil {
		t.Fatal(err)
	}
	uc := newSync(ports, reviewer)
	first, err := uc.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Merged, []string{"175"}) || len(first.Abandoned) != 0 || progressOf(ports, "176") != cell.Abandoned {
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
	ports, reviewer = newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	finished, err := finishReviewed(context.Background(), ports, "group-cell-1", (*cell.CommanderCell).MarkMerged)
	if err != nil || !finished {
		t.Fatalf("finished = %v, err = %v", finished, err)
	}
	finished, err = finishReviewed(context.Background(), ports, "group-cell-1", (*cell.CommanderCell).MarkAbandoned)
	if err != nil || finished || progressOf(ports, "175") != cell.Merged {
		t.Fatalf("finished = %v, err = %v, progress = %s", finished, err, progressOf(ports, "175"))
	}
}

func TestSyncはReview設定がなければPRを見ずにエントリの開始だけを行う(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	ports.config.ReviewDriverType = template.NoReview
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	// Without a provider nothing finishes 175 and 176, so 177 and 178 keep waiting;
	// release 178 by hand to see an entry start.
	if _, err := (MarkCellAbandonedUseCase{Cells: ports}).Execute(context.Background(), MarkCellAbandonedInput{Cell: "176"}); err != nil {
		t.Fatal(err)
	}
	output, err := newSync(ports, reviewer).Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := issuesOf(output.Started); !reflect.DeepEqual(got, []string{"178"}) || len(output.Merged) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if reviewer.polls["180"] != 0 || progressOf(ports, "175") != cell.InReview {
		t.Fatalf("sync read PRs without a provider: polls = %v", reviewer.polls)
	}
}

func TestSyncはPRを取得できないCellがあっても他のCellとエントリの開始を続ける(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.fetchErr = map[string]error{"180": errors.New("rate limited")}
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	output, err := newSync(ports, reviewer).Execute(context.Background())
	if err == nil || !strings.Contains(err.Error(), "cell 175") || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(output.Merged, []string{"176"}) || !reflect.DeepEqual(issuesOf(output.Started), []string{"178"}) {
		t.Fatalf("output = %#v", output)
	}
	if progressOf(ports, "175") != cell.InReview {
		t.Fatalf("progress = %s", progressOf(ports, "175"))
	}
}

// failingCleanSource fails to remove the worktrees whose path contains worktree
// and passes every other source call to the fake ports.
type failingCleanSource struct {
	*fakePorts
	worktree string
}

func (f failingCleanSource) Source(driver template.SourceDriverType) (SourcePort, error) {
	if _, err := f.fakePorts.Source(driver); err != nil {
		return nil, err
	}
	return f, nil
}

func (f failingCleanSource) CleanSource(ctx context.Context, resource cell.SourceResource) error {
	if strings.Contains(resource.WorktreePath, f.worktree) {
		f.calls = append(f.calls, "source:clean-failed")
		return errors.New("remove worktree")
	}
	return f.fakePorts.CleanSource(ctx, resource)
}

func indexOf(calls []string, call string, last bool) int {
	found := -1
	for i, current := range calls {
		if current == call {
			if !last {
				return i
			}
			found = i
		}
	}
	return found
}

// Sync cleans the Cell it merged and the one merged before it, then forks.
func TestSyncはこのSyncでmergedにしたCellも事前にmergedだったCellもcleanしてからエントリを開始する(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	// paracell merged finished 176 before sync, so sync does not read its PR.
	if _, err := (MarkCellMergedUseCase{Cells: ports}).Execute(context.Background(), MarkCellMergedInput{Cell: "176"}); err != nil {
		t.Fatal(err)
	}

	output, err := newSync(ports, reviewer).Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(output.Merged, []string{"175"}) || !reflect.DeepEqual(output.Cleaned, []string{"175", "176"}) || len(output.CleanFailed) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if got := issuesOf(output.Started); !reflect.DeepEqual(got, []string{"177", "178"}) {
		t.Fatalf("started = %#v", got)
	}
	if progressOf(ports, "175") != "" || progressOf(ports, "176") != "" || len(ports.cells.Groups) != 2 {
		t.Fatalf("merged Cells stay in the state: %#v", ports.cells.Groups)
	}
	if lastClean, firstCreate := indexOf(ports.calls, "celldir:remove", true), indexOf(ports.calls, "source:create", false); lastClean < 0 || firstCreate < 0 || lastClean > firstCreate {
		t.Fatalf("sync forked before cleaning: %q", ports.calls)
	}
}

// Sync leaves abandoned, in progress, and in review Cells alone.
func TestSyncはabandonedと実装中とレビュー中のCellをcleanしない(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalNone)}
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestClosed)}
	third := newUsecaseCellSet(t, [3]string{"cell-3", "179", "feat"})
	ports.cells.Groups = append(ports.cells.Groups, third.Groups...)
	ports.cells.Commanders = append(ports.cells.Commanders, third.Commanders...)

	output, err := newSync(ports, reviewer).Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if len(output.Cleaned)+len(output.CleanFailed) != 0 || !reflect.DeepEqual(output.Abandoned, []string{"176"}) {
		t.Fatalf("output = %#v", output)
	}
	if progressOf(ports, "175") != cell.InReview || progressOf(ports, "176") != cell.Abandoned || progressOf(ports, "179") != cell.InProgress {
		t.Fatalf("state = %#v", ports.cells)
	}
	for _, call := range ports.calls {
		if call == "source:clean" || call == "celldir:remove" || call == "workspace:clean" || call == "containers:clean" {
			t.Fatalf("sync cleaned an unmerged Cell: %q", ports.calls)
		}
	}
}

// A failed clean is reported while the other clean and the starts go on,
// and the Cell stays for the next sync.
func TestSyncはcleanに失敗したCellがあっても他のCellのcleanとエントリの開始を続ける(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	uc := newSync(ports, reviewer)
	uc.Clean.SourceFactory = failingCleanSource{fakePorts: ports, worktree: "175"}

	output, err := uc.Execute(context.Background())

	if err == nil || !strings.Contains(err.Error(), `clean cell "175"`) || !strings.Contains(err.Error(), "remove worktree") {
		t.Fatalf("error = %v", err)
	}
	if len(output.CleanFailed) != 1 || output.CleanFailed[0].Cell != "175" || !strings.Contains(output.CleanFailed[0].Err.Error(), "remove worktree") {
		t.Fatalf("clean failed = %#v", output.CleanFailed)
	}
	if !reflect.DeepEqual(output.Cleaned, []string{"176"}) || !reflect.DeepEqual(issuesOf(output.Started), []string{"177", "178"}) {
		t.Fatalf("output = %#v", output)
	}
	if progressOf(ports, "175") != cell.Merged || progressOf(ports, "176") != "" {
		t.Fatalf("state = %#v", ports.cells)
	}
	if indexOf(ports.calls, "source:clean-failed", false) < 0 {
		t.Fatalf("the failing worktree was not tried: %q", ports.calls)
	}

	// The next sync retries the clean, after the first one removed part of 175.
	uc.Clean.SourceFactory = ports
	retried, err := uc.Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(retried.Cleaned, []string{"175"}) || len(retried.CleanFailed) != 0 || progressOf(ports, "175") != "" {
		t.Fatalf("output = %#v, state = %#v", retried, ports.cells)
	}
}

// failingLoadCells fails the LoadCells call numbered failOn and passes every
// other call to the fake ports.
type failingLoadCells struct {
	*fakePorts
	failOn int
	loads  *int
	err    error
}

func (f failingLoadCells) LoadCells(ctx context.Context) (CellSet, error) {
	*f.loads++
	if *f.loads == f.failOn {
		return CellSet{}, f.err
	}
	return f.fakePorts.LoadCells(ctx)
}

func TestSyncはcleanの前に状態を読めないかCellGroupがないとエラーにしてエントリの開始を続ける(t *testing.T) {
	loadErr := errors.New("load cells")
	for _, tc := range []struct {
		name    string
		setup   func(*fakePorts, *SyncCellsUseCase)
		check   func(*testing.T, SyncCellsOutput, error)
		started []string
	}{
		{
			name: "missing CellGroup",
			setup: func(ports *fakePorts, uc *SyncCellsUseCase) {
				ports.cells.Commanders[1].Progress = cell.Merged
				ports.cells.Groups = ports.cells.Groups[:1]
			},
			// entry-176 has no CellGroup any more, so sync forks it again.
			started: []string{"176"},
			check: func(t *testing.T, output SyncCellsOutput, err error) {
				if len(output.CleanFailed) != 1 || output.CleanFailed[0].Cell != "group-cell-2" || output.CleanFailed[0].Err == nil {
					t.Fatalf("clean failed = %#v", output.CleanFailed)
				}
				if err == nil || !strings.Contains(err.Error(), `clean cell "group-cell-2"`) {
					t.Fatalf("error = %v", err)
				}
			},
		},
		{
			name: "LoadCells error",
			setup: func(ports *fakePorts, uc *SyncCellsUseCase) {
				if _, err := (MarkCellMergedUseCase{Cells: ports}).Execute(context.Background(), MarkCellMergedInput{Cell: "175"}); err != nil {
					t.Fatal(err)
				}
				// The first load reflects the Reviews; the second one cleans.
				uc.Cells = failingLoadCells{fakePorts: ports, failOn: 2, loads: new(int), err: loadErr}
			},
			check: func(t *testing.T, output SyncCellsOutput, err error) {
				if !errors.Is(err, loadErr) || len(output.Cleaned)+len(output.CleanFailed) != 0 {
					t.Fatalf("output = %#v, err = %v", output, err)
				}
			},
			// 175 is merged but not cleaned; 177 no longer waits for it.
			started: []string{"177"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ports, reviewer := newSyncPorts(t)
			ports.cells.Reviews = nil
			uc := newSync(ports, reviewer)
			tc.setup(ports, &uc)

			output, err := uc.Execute(context.Background())

			tc.check(t, output, err)
			if got := issuesOf(output.Started); !reflect.DeepEqual(got, tc.started) {
				t.Fatalf("started = %#v", got)
			}
		})
	}
}

func TestSyncはmergedのCellをcleanしてもレビュー中の他のCellのReviewを残す(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	reviewer.reports["190"] = []PullRequestReport{openReport(review.ApprovalNone)}
	uc := newSync(ports, reviewer)

	output, err := uc.Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(output.Cleaned, []string{"175"}) || progressOf(ports, "176") != cell.InReview {
		t.Fatalf("output = %#v, state = %#v", output, ports.cells)
	}
	if len(ports.cells.Reviews) != 1 || ports.cells.Reviews[0].CellGroupID != "group-cell-2" {
		t.Fatalf("reviews = %#v", ports.cells.Reviews)
	}

	// The next sync still reads the PR of 176, so its merge is reflected and cleaned.
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	next, err := uc.Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.Merged, []string{"176"}) || !reflect.DeepEqual(next.Cleaned, []string{"176"}) || len(ports.cells.Reviews) != 0 {
		t.Fatalf("output = %#v, reviews = %#v", next, ports.cells.Reviews)
	}
}

func TestSyncはmergedのCellのIDと同じissueを持つabandonedのCellをcleanしない(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalNone)}
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	// An abandoned Cell whose issue is the ID of the merged 176 comes first.
	abandoned := newUsecaseCellSet(t, [3]string{"cell-0", "group-cell-2", "feat"})
	abandoned.Commanders[0].Progress = cell.Abandoned
	ports.cells.Groups = append(abandoned.Groups, ports.cells.Groups...)
	ports.cells.Commanders = append(abandoned.Commanders, ports.cells.Commanders...)

	output, err := newSync(ports, reviewer).Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(output.Cleaned, []string{"176"}) || len(output.CleanFailed) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if progressOf(ports, "group-cell-2") != cell.Abandoned || progressOf(ports, "176") != "" {
		t.Fatalf("state = %#v", ports.cells)
	}
}

func TestCleanはBySyncならmergedでないCellを消さず状態も変えない(t *testing.T) {
	ports, _ := newSyncPorts(t)
	ports.cells.Commanders[0].Progress = cell.Abandoned

	err := newCleanCellUseCase(ports).Execute(context.Background(), CleanCellInput{Cell: "group-cell-1", BySync: true})

	if err == nil || !strings.Contains(err.Error(), "not cleaned by sync") {
		t.Fatalf("error = %v", err)
	}
	if progressOf(ports, "175") != cell.Abandoned || len(ports.cells.Reviews) != 2 || ports.saves != 0 {
		t.Fatalf("state = %#v", ports.cells)
	}
	for _, call := range ports.calls {
		if call == "source:clean" || call == "celldir:remove" || call == "workspace:clean" || call == "containers:clean" {
			t.Fatalf("clean removed resources: %q", ports.calls)
		}
	}
}
