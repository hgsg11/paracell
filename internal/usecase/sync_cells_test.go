package usecase

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/template"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func pathsOf(t *testing.T, values []string) []plan.WorkspacePath {
	t.Helper()
	var paths []plan.WorkspacePath
	for _, value := range values {
		path, err := plan.NewWorkspacePath(value)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	return paths
}

func planTicket(t *testing.T, set *CellSet, ticketID string, modify []string, create []string) {
	t.Helper()
	item, err := plan.NewPlan(ticketID, pathsOf(t, modify), pathsOf(t, create))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := set.Plans.Add(item, plan.NewExistingPaths(pathsOf(t, modify))); err != nil {
		t.Fatal(err)
	}
}

func addWaitingTicket(t *testing.T, set *CellSet, ticketID string, issue string, modify []string, create []string) {
	t.Helper()
	waiting, err := ticket.DevelopmentTicketFactory{}.Restore(ticketID, issue, "title of "+issue, string(ticket.Waiting), 1)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := queue.QueueEntryFactory{}.Restore("entry-"+issue, ticketID, "feat", "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	set.Tickets = append(set.Tickets, waiting)
	set.QueueEntries = append(set.QueueEntries, entry)
	planTicket(t, set, ticketID, modify, create)
}

func newSyncPorts(t *testing.T) (*fakePorts, *fakeReview) {
	t.Helper()
	ports, reviewer := newReviewPorts(t)
	second := newUsecaseCellSet(t, [3]string{"cell-2", "176", "feat"})
	ports.cells.Groups = append(ports.cells.Groups, second.Groups...)
	ports.cells.Commanders = append(ports.cells.Commanders, second.Commanders...)
	ports.cells.Tickets = append(ports.cells.Tickets, second.Tickets...)
	source, err := cell.NewSource("api", "origin/main", "feat/176")
	if err != nil {
		t.Fatal(err)
	}
	target, err := cell.NewTargetCell("t-176", "group-cell-2", "api", &source, nil)
	if err != nil {
		t.Fatal(err)
	}
	ports.cells.Targets = append(ports.cells.Targets, target)
	planTicket(t, &ports.cells, "ticket-cell-1", []string{"a.go"}, nil)
	planTicket(t, &ports.cells, "ticket-cell-2", []string{"b.go"}, nil)
	addWaitingTicket(t, &ports.cells, "ticket-177", "177", []string{"a.go"}, nil)
	addWaitingTicket(t, &ports.cells, "ticket-178", "178", []string{"b.go"}, nil)
	ports.setTicketStatus(t, "175", ticket.InReview)
	ports.setTicketStatus(t, "176", ticket.InReview)
	for _, r := range []struct{ id, ticketID, target, number string }{{"review-1", "ticket-cell-1", "t-api", "180"}, {"review-2", "ticket-cell-2", "t-176", "190"}} {
		ref, err := review.NewPullRequestRef(r.target, r.number)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := review.NewReview(r.id, r.ticketID, []review.PullRequestRef{ref})
		if err != nil {
			t.Fatal(err)
		}
		ports.cells.Reviews = append(ports.cells.Reviews, saved)
	}
	return ports, reviewer
}

func newSync(ports *fakePorts, reviewer *fakeReview) SyncCellsUseCase {
	fork := newForkCellUseCase(ports)
	fork.IDs = &sequenceIDGenerator{next: 100}
	return SyncCellsUseCase{Config: ports, Cells: ports, ReviewFactory: reviewer, Clean: newCleanCellUseCase(ports), Fork: fork}
}

func hasCell(ports *fakePorts, issue string) bool {
	for _, group := range ports.cells.Groups {
		if group.Issue == issue {
			return true
		}
	}
	return false
}

func statusOf(t *testing.T, ports *fakePorts, issue string) ticket.TicketStatus {
	t.Helper()
	return ports.ticketOf(t, issue).Status
}

func TestSync_AC7_全部mergeならマージ済み全部closeなら実装対象外にしPlanとReviewを外して後続を開始する(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestClosed)}

	output, err := newSync(ports, reviewer).Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(output.Merged, []string{"175"}) || !reflect.DeepEqual(output.Excluded, []string{"176"}) || len(output.Undecided) != 0 || len(output.Failed) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if got := startedTicketIssues(output.Started); !reflect.DeepEqual(got, []string{"177", "178"}) {
		t.Fatalf("started = %#v", got)
	}
	if !reflect.DeepEqual(output.Cleaned, []string{"175"}) || hasCell(ports, "175") || statusOf(t, ports, "175") != ticket.Merged || statusOf(t, ports, "176") != ticket.Excluded || len(ports.cells.Reviews) != 0 {
		t.Fatalf("output = %#v, state = %#v", output, ports.cells)
	}
	if _, ok := ports.cells.Plans.Plan("ticket-cell-1"); ok {
		t.Fatalf("merged ticket keeps its plan: %#v", ports.cells.Plans)
	}
	if statusOf(t, ports, "177") != ticket.Implementing || statusOf(t, ports, "178") != ticket.Implementing || len(ports.cells.QueueEntries) != 0 {
		t.Fatalf("tickets = %#v, entries = %#v", ports.cells.Tickets, ports.cells.QueueEntries)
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
	if len(output.Merged)+len(output.Excluded)+len(output.Undecided)+len(output.Started) != 0 {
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
	if !reflect.DeepEqual(output.Undecided, []string{"175"}) || len(output.Merged)+len(output.Excluded)+len(output.Started) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if statusOf(t, ports, "175") != ticket.InReview || len(ports.cells.Reviews) != 2 {
		t.Fatalf("mixed outcome changed the state: %#v", ports.cells)
	}
}

func TestSyncは何度実行しても同じで先に終端にされたCellには何もしない(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	if _, err := (MarkCellAbandonedUseCase{Cells: ports}).Execute(context.Background(), MarkCellAbandonedInput{Cell: "176"}); err != nil {
		t.Fatal(err)
	}
	uc := newSync(ports, reviewer)
	first, err := uc.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Merged, []string{"175"}) || len(first.Excluded) != 0 || statusOf(t, ports, "176") != ticket.Excluded {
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

	ports, reviewer = newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	finished, err := finishReviewed(context.Background(), ports, "ticket-cell-1", mergeTicket)
	if err != nil || !finished {
		t.Fatalf("finished = %v, err = %v", finished, err)
	}
	finished, err = finishReviewed(context.Background(), ports, "ticket-cell-1", excludeTicket)
	if err != nil || finished || statusOf(t, ports, "175") != ticket.Merged {
		t.Fatalf("finished = %v, err = %v, status = %s", finished, err, statusOf(t, ports, "175"))
	}
}

func TestSyncはReview設定がなければPRを見ずにエントリの開始だけを行う(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	ports.config.ReviewDriverType = template.NoReview
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	if _, err := (MarkCellAbandonedUseCase{Cells: ports}).Execute(context.Background(), MarkCellAbandonedInput{Cell: "176"}); err != nil {
		t.Fatal(err)
	}
	output, err := newSync(ports, reviewer).Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := startedTicketIssues(output.Started); !reflect.DeepEqual(got, []string{"178"}) || len(output.Merged) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if reviewer.polls["180"] != 0 || statusOf(t, ports, "175") != ticket.InReview {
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
	if !reflect.DeepEqual(output.Merged, []string{"176"}) || !reflect.DeepEqual(startedTicketIssues(output.Started), []string{"178"}) {
		t.Fatalf("output = %#v", output)
	}
	if statusOf(t, ports, "175") != ticket.InReview {
		t.Fatalf("status = %s", statusOf(t, ports, "175"))
	}
}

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

func TestSyncはこのSyncでmergedにしたCellも事前にmergedだったCellもcleanしてからエントリを開始する(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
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
	if got := startedTicketIssues(output.Started); !reflect.DeepEqual(got, []string{"177", "178"}) {
		t.Fatalf("started = %#v", got)
	}
	if hasCell(ports, "175") || hasCell(ports, "176") || len(ports.cells.Groups) != 2 {
		t.Fatalf("merged Cells stay in the state: %#v", ports.cells.Groups)
	}
	if lastClean, firstCreate := indexOf(ports.calls, "celldir:remove", true), indexOf(ports.calls, "source:create", false); lastClean < 0 || firstCreate < 0 || lastClean > firstCreate {
		t.Fatalf("sync forked before cleaning: %q", ports.calls)
	}
}

func TestSyncは実装対象外と実装中とレビュー中のチケットのCellをcleanしない(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalNone)}
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestClosed)}
	third := newUsecaseCellSet(t, [3]string{"cell-3", "179", "feat"})
	ports.cells.Groups = append(ports.cells.Groups, third.Groups...)
	ports.cells.Commanders = append(ports.cells.Commanders, third.Commanders...)
	ports.cells.Tickets = append(ports.cells.Tickets, third.Tickets...)

	output, err := newSync(ports, reviewer).Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if len(output.Cleaned)+len(output.CleanFailed) != 0 || !reflect.DeepEqual(output.Excluded, []string{"176"}) {
		t.Fatalf("output = %#v", output)
	}
	if statusOf(t, ports, "175") != ticket.InReview || statusOf(t, ports, "176") != ticket.Excluded || statusOf(t, ports, "179") != ticket.Implementing || !hasCell(ports, "175") || !hasCell(ports, "176") || !hasCell(ports, "179") {
		t.Fatalf("state = %#v", ports.cells)
	}
	for _, call := range ports.calls {
		if call == "source:clean" || call == "celldir:remove" || call == "workspace:clean" || call == "containers:clean" {
			t.Fatalf("sync cleaned an unmerged Cell: %q", ports.calls)
		}
	}
}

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
	if !reflect.DeepEqual(output.Cleaned, []string{"176"}) || !reflect.DeepEqual(startedTicketIssues(output.Started), []string{"177", "178"}) {
		t.Fatalf("output = %#v", output)
	}
	if !hasCell(ports, "175") || statusOf(t, ports, "175") != ticket.Merged || hasCell(ports, "176") {
		t.Fatalf("state = %#v", ports.cells)
	}
	if indexOf(ports.calls, "source:clean-failed", false) < 0 {
		t.Fatalf("the failing worktree was not tried: %q", ports.calls)
	}

	uc.Clean.SourceFactory = ports
	retried, err := uc.Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(retried.Cleaned, []string{"175"}) || len(retried.CleanFailed) != 0 || hasCell(ports, "175") {
		t.Fatalf("output = %#v, state = %#v", retried, ports.cells)
	}
}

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

func TestSyncはcleanの前に状態を読めなければエラーにして開始を続ける(t *testing.T) {
	loadErr := errors.New("load cells")
	ports, reviewer := newSyncPorts(t)
	ports.cells.Reviews = nil
	uc := newSync(ports, reviewer)
	if _, err := (MarkCellMergedUseCase{Cells: ports}).Execute(context.Background(), MarkCellMergedInput{Cell: "175"}); err != nil {
		t.Fatal(err)
	}
	uc.Cells = failingLoadCells{fakePorts: ports, failOn: 2, loads: new(int), err: loadErr}

	output, err := uc.Execute(context.Background())

	if !errors.Is(err, loadErr) || len(output.Cleaned)+len(output.CleanFailed) != 0 {
		t.Fatalf("output = %#v, err = %v", output, err)
	}
	if got := startedTicketIssues(output.Started); !reflect.DeepEqual(got, []string{"177"}) {
		t.Fatalf("started = %#v", got)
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
	if !reflect.DeepEqual(output.Cleaned, []string{"175"}) || statusOf(t, ports, "176") != ticket.InReview {
		t.Fatalf("output = %#v, state = %#v", output, ports.cells)
	}
	if len(ports.cells.Reviews) != 1 || ports.cells.Reviews[0].TicketID != "ticket-cell-2" {
		t.Fatalf("reviews = %#v", ports.cells.Reviews)
	}

	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	next, err := uc.Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.Merged, []string{"176"}) || !reflect.DeepEqual(next.Cleaned, []string{"176"}) || len(ports.cells.Reviews) != 0 {
		t.Fatalf("output = %#v, reviews = %#v", next, ports.cells.Reviews)
	}
}

func TestSyncはマージ済みのCellのIDと同じissueを持つ実装対象外のCellをcleanしない(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalNone)}
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestMerged)}
	excluded := newUsecaseCellSet(t, [3]string{"cell-0", "group-cell-2", "feat"})
	excluded.Tickets[0].Status = ticket.Excluded
	ports.cells.Groups = append(excluded.Groups, ports.cells.Groups...)
	ports.cells.Commanders = append(excluded.Commanders, ports.cells.Commanders...)
	ports.cells.Tickets = append(ports.cells.Tickets, excluded.Tickets...)

	output, err := newSync(ports, reviewer).Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(output.Cleaned, []string{"176"}) || len(output.CleanFailed) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if !hasCell(ports, "group-cell-2") || hasCell(ports, "176") {
		t.Fatalf("state = %#v", ports.cells)
	}
}

func TestCleanはBySyncならチケットがマージ済みでないCellを消さず状態も変えない(t *testing.T) {
	ports, _ := newSyncPorts(t)
	ports.setTicketStatus(t, "175", ticket.Excluded)

	err := newCleanCellUseCase(ports).Execute(context.Background(), CleanCellInput{Cell: "group-cell-1", BySync: true})

	if err == nil || !strings.Contains(err.Error(), "not cleaned by sync") {
		t.Fatalf("error = %v", err)
	}
	if !hasCell(ports, "175") || len(ports.cells.Reviews) != 2 || ports.saves != 0 {
		t.Fatalf("state = %#v", ports.cells)
	}
	for _, call := range ports.calls {
		if call == "source:clean" || call == "celldir:remove" || call == "workspace:clean" || call == "containers:clean" {
			t.Fatalf("clean removed resources: %q", ports.calls)
		}
	}
}

func TestSyncは全部closeでも依存しているPlanがあれば人の判断待ちとして報告し状態を変えない(t *testing.T) {
	ports, reviewer := newSyncPorts(t)
	reviewer.reports["180"] = []PullRequestReport{openReport(review.ApprovalNone)}
	reviewer.reports["190"] = []PullRequestReport{stateReport(review.PullRequestClosed)}
	ports.cells.Plans = plan.NewPlans()
	planTicket(t, &ports.cells, "ticket-cell-1", []string{"a.go"}, nil)
	planTicket(t, &ports.cells, "ticket-cell-2", nil, []string{"new.go"})
	planTicket(t, &ports.cells, "ticket-177", []string{"a.go"}, nil)
	planTicket(t, &ports.cells, "ticket-178", []string{"new.go"}, nil)

	output, err := newSync(ports, reviewer).Execute(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if len(output.Held) != 1 || output.Held[0].Cell != "176" || !strings.Contains(output.Held[0].Err.Error(), "issues 178") || len(output.Excluded) != 0 {
		t.Fatalf("output = %#v", output)
	}
	if statusOf(t, ports, "176") != ticket.InReview || len(ports.cells.Reviews) != 2 {
		t.Fatalf("held ticket changed: %#v", ports.cells)
	}
	if _, ok := ports.cells.Plans.Plan("ticket-cell-2"); !ok {
		t.Fatal("held ticket lost its plan")
	}
}
