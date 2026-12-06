package usecase

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/adapter/id"
	"github.com/hgsg11/paracell/internal/domain"
	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/queue"
	"github.com/hgsg11/paracell/internal/domain/review"
	"github.com/hgsg11/paracell/internal/domain/template"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func TestForkCellは新しいTemplateからCellを作る(t *testing.T) {
	ports := newFakePorts()
	usecase := newForkCellUseCase(ports)
	commanderCell, err := usecase.Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat"})
	if err != nil {
		t.Fatal(err)
	}
	group := ports.groupOf(t, commanderCell)
	if group.Template() != "feat" || len(ports.cells.Targets) != 1 || group.Creation().Status() != cell.CreationReady {
		t.Fatalf("cell = %#v, group = %#v", commanderCell, group)
	}
	if !reflect.DeepEqual(commanderCell, ports.cells.Commanders[0]) || commanderCell.Version() == 0 {
		t.Fatalf("returned cell %#v is not the stored %#v", commanderCell, ports.cells.Commanders[0])
	}
	if got := ports.createdSources[0].Branch(); got != "feat/42" {
		t.Fatalf("branch = %q, want feat/42", got)
	}
	if group.SourceDriver() != "git" || group.ContainerDriver() != "none" || group.NotificationDriver() != "none" || commanderCell.Workspace().Driver() != "tmux" {
		t.Fatalf("drivers = %#v / %#v", group, commanderCell.Workspace())
	}
	wantCalls := []string{
		"factory:source:git",
		"factory:container:none",
		"factory:workspace:tmux",
		"source:create",
		"containers:create",
		"workspace:create",
	}
	if !reflect.DeepEqual(ports.calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", ports.calls, wantCalls)
	}
	if got := ports.workspaceResource.WorkingDirectory(); got != ".paracell/cells/42" {
		t.Fatalf("WorkingDirectory = %q, want .paracell/cells/42", got)
	}
}

func TestForkCellはsourceを持つTargetがないTemplateではプロジェクトのルートでWorkspaceだけを作る(t *testing.T) {
	ports := newFakePorts()
	commander, _ := template.NewCommanderCellSpec("workspace", template.NewWorkspaceTemplate(nil))
	tmpl, _ := template.NewUnresolvedTemplate("requirements", &commander, nil, nil)
	ports.config, _ = template.NewTemplates("myapp", []template.Template{tmpl}, template.Tmux, template.None, template.Git, template.NoNotification, nil, nil)
	commanderCell, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "requirements"})
	if err != nil {
		t.Fatal(err)
	}
	if group := ports.groupOf(t, commanderCell); group.Creation().Status() != cell.CreationReady || len(ports.cells.Targets) != 0 {
		t.Fatalf("group = %#v, targets = %#v", group, ports.cells.Targets)
	}
	if len(ports.createdSources) != 0 {
		t.Fatalf("created sources = %#v", ports.createdSources)
	}
	if got := ports.workspaceResource.WorkingDirectory(); got != "." {
		t.Fatalf("WorkingDirectory = %q, want project root", got)
	}
}

func TestForkCellはPrefixをTemplateから独立してSourceへ適用する(t *testing.T) {
	ports := newFakePorts()
	ports.config, _ = template.NewTemplates("myapp", ports.config.Templates, template.Tmux, template.None, template.Git, template.NoNotification, map[string]string{"feat": "feature/", "topic": "work-"}, nil)
	_, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat", Prefix: "topic"})
	if err != nil {
		t.Fatal(err)
	}
	if got := ports.createdSources[0].Branch(); got != "work-42" {
		t.Fatalf("branch = %q, want work-42", got)
	}
}

func TestForkCellは未定義Prefixを拒否する(t *testing.T) {
	ports := newFakePorts()
	_, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat", Prefix: "unknown"})
	if err == nil || !strings.Contains(err.Error(), `prefix "unknown" not found`) {
		t.Fatalf("error = %v", err)
	}
	if len(ports.cells.Commanders) != 0 || len(ports.cells.Groups) != 0 {
		t.Fatalf("created cells = %#v", ports.cells)
	}
}

func TestForkCellはIssueかCell名が重複するCellを作らない(t *testing.T) {
	for _, input := range []struct{ existing, issue, message string }{
		{existing: "42", issue: "42", message: `issue "42" already exists`},
		{existing: "feat/42", issue: "feat-42", message: `name "feat-42" already exists`},
	} {
		t.Run(input.issue, func(t *testing.T) {
			ports := newFakePorts()
			ports.cells = newUsecaseCellSet(t, [3]string{"cell-0", input.existing, "feat"})
			_, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: input.issue, Template: "feat"})
			if err == nil || !strings.Contains(err.Error(), input.message) {
				t.Fatalf("error = %v", err)
			}
			if len(ports.cells.Groups) != 1 || len(ports.cells.Commanders) != 1 || len(ports.calls) != 0 {
				t.Fatalf("cells = %#v, calls = %#v", ports.cells, ports.calls)
			}
		})
	}
}

func TestForkCellはSource作成失敗時も作成対象をCellに保持する(t *testing.T) {
	ports := newFakePorts()
	ports.createSourceErr = errors.New("create source")

	_, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat"})
	if !errors.Is(err, ports.createSourceErr) {
		t.Fatalf("error = %v", err)
	}
	if len(ports.cells.Commanders) != 1 || len(ports.cells.Groups) != 1 {
		t.Fatalf("cells = %#v", ports.cells)
	}
	group := ports.cells.Groups[0]
	if group.Creation().Status() != cell.CreationFailed || group.Creation().FailedStage() != cell.CreationStageSource || group.Creation().LastError() != "create source" {
		t.Fatalf("group = %#v", group)
	}
	for _, resource := range cell.BuildSourceResourcesService(group, ports.cells.Targets) {
		if err := ports.CleanSource(context.Background(), resource); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := ports.cleanedSources, []cell.SourceResource{cell.NewSourceResource(".", ".paracell/cells/42", "main", "feat/42")}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleaned sources = %#v, want %#v", got, want)
	}
}

func TestForkCellは保存時の版の競合を作成失敗として伝える(t *testing.T) {
	ports := newFakePorts()
	ports.conflictOnSave = 2
	_, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat"})
	if !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(err.Error(), "save source stage") {
		t.Fatalf("error = %v", err)
	}
}

type fakePorts struct {
	config             template.Templates
	configErr          error
	cells              CellSet
	calls              []string
	saves              int
	conflictOnSave     int
	createSourceErr    error
	createWorkspaceErr error
	cleanSourceErr     error
	copyErr            error
	copiedPaths        []string
	cellDirectories    []string
	cleanedSources     []cell.SourceResource
	createdSources     []cell.SourceResource
	containerResources cell.ContainerResources
	workspaceResource  cell.WorkspaceResource
}

func newFakePorts() *fakePorts {
	source, _ := template.NewSourceTemplate(".", "main")
	target, _ := template.NewTargetCellSpec("repository", &source, nil)
	commander, _ := template.NewCommanderCellSpec("workspace", template.NewWorkspaceTemplate(nil))
	tmpl, _ := template.NewUnresolvedTemplate("feat", &commander, []template.TargetCellSpec{target}, nil)
	workspaceDriver, _ := template.NewWorkspaceDriverType("tmux")
	sourceDriver, _ := template.NewSourceDriverType("git")
	notificationDriver, _ := template.NewNotificationDriverType("")
	templates, _ := template.NewTemplates("myapp", []template.Template{tmpl}, workspaceDriver, template.NewContainerDriverType(""), sourceDriver, notificationDriver, nil, nil)
	return &fakePorts{config: templates}
}

func newForkCellUseCase(ports *fakePorts) ForkCellUseCase {
	return ForkCellUseCase{
		Config: ports, Cells: ports, SourceFactory: ports, CellDirectory: ports,
		ContainerFactory: ports, WorkspaceFactory: ports, IDs: &sequenceIDGenerator{},
	}
}

func newCleanCellUseCase(ports *fakePorts) CleanCellUseCase {
	return CleanCellUseCase{Cells: ports, SourceFactory: ports, CellDirectory: ports, ContainerFactory: ports, WorkspaceFactory: ports}
}

func (f *fakePorts) groupOf(t *testing.T, commander cell.CommanderCell) cell.CellGroup {
	t.Helper()
	group, ok := f.cells.group(commander.CellGroupID())
	if !ok {
		t.Fatalf("CellGroup %q not found in %#v", commander.CellGroupID(), f.cells.Groups)
	}
	return group
}

func (f *fakePorts) Load(context.Context) (template.Templates, error) {
	return f.config, f.configErr
}

func (f *fakePorts) LoadCells(context.Context) (CellSet, error) {
	return copyCellSet(f.cells), nil
}

func (f *fakePorts) UpdateCells(_ context.Context, update func(CellSet) (CellSet, error)) error {
	f.saves++
	next, err := update(copyCellSet(f.cells))
	if err != nil {
		return err
	}
	next = copyCellSet(next)
	if f.saves == f.conflictOnSave {
		return fmt.Errorf("%w: injected", domain.ErrVersionConflict)
	}
	if err := advanceVersions(f.cells.Groups, next.Groups, "CellGroup", cell.CellGroup.ID, cell.CellGroup.Version, groupWithVersion); err != nil {
		return err
	}
	if err := advanceVersions(f.cells.Commanders, next.Commanders, "CommanderCell", cell.CommanderCell.ID, cell.CommanderCell.Version, commanderWithVersion); err != nil {
		return err
	}
	if err := advanceVersions(f.cells.Targets, next.Targets, "TargetCell", cell.TargetCell.ID, cell.TargetCell.Version, targetWithVersion); err != nil {
		return err
	}
	if err := advanceVersions(f.cells.Dependencies, next.Dependencies, "DependencyCell", cell.DependencyCell.ID, cell.DependencyCell.Version, dependencyWithVersion); err != nil {
		return err
	}
	for i, current := range next.Tickets {
		previous, existed := ticket.FindTicket(f.cells.Tickets, current.ID)
		if !existed {
			if current.Version != 0 {
				return fmt.Errorf("new ticket %q must not have a version", current.ID)
			}
			next.Tickets[i].Version = 1
			continue
		}
		if previous == current {
			continue
		}
		if current.Version != previous.Version {
			return fmt.Errorf("%w: ticket %q", domain.ErrVersionConflict, current.ID)
		}
		next.Tickets[i].Version++
	}
	if len(next.Tickets) < len(f.cells.Tickets) {
		return fmt.Errorf("tickets cannot be deleted")
	}
	if !reflect.DeepEqual(next.Plans.Items, f.cells.Plans.Items) {
		if next.Plans.Version != f.cells.Plans.Version {
			return fmt.Errorf("%w: plans", domain.ErrVersionConflict)
		}
		next.Plans.Version++
	}
	for i, entry := range next.QueueEntries {
		if entry.Version == 0 {
			next.QueueEntries[i].Version = 1
		}
	}
	for i, rev := range next.Reviews {
		if rev.Version == 0 {
			next.Reviews[i].Version = 1
		}
	}
	f.cells = next
	return nil
}

func advanceVersions[T any](previous []T, next []T, kind string, id func(T) string, version func(T) uint64, withVersion func(T, uint64) T) error {
	stored := make(map[string]T, len(previous))
	for _, item := range previous {
		stored[id(item)] = item
	}
	for i, item := range next {
		before, existed := stored[id(item)]
		if !existed {
			if version(item) != 0 {
				return fmt.Errorf("new %s %q must not have a version", kind, id(item))
			}
			next[i] = withVersion(item, 1)
			continue
		}
		if reflect.DeepEqual(item, before) {
			continue
		}
		if version(before) != 0 && reflect.DeepEqual(withVersion(item, version(before)), before) {
			next[i] = before
			continue
		}
		if version(item) != version(before) {
			return fmt.Errorf("%w: %s %q", domain.ErrVersionConflict, kind, id(item))
		}
		next[i] = withVersion(item, version(before)+1)
	}
	return nil
}

func groupWithVersion(group cell.CellGroup, version uint64) cell.CellGroup {
	creation := group.Creation()
	restored, err := cell.CellGroupFactory{}.Restore(group.ID(), group.TicketID(), group.Issue(), group.Project(), group.Template(), group.SourceDriver(), group.ContainerDriver(), group.NotificationDriver(), string(creation.Status()), string(creation.FailedStage()), creation.LastError(), version)
	if err != nil {
		panic(err)
	}
	return restored
}

func commanderWithVersion(commander cell.CommanderCell, version uint64) cell.CommanderCell {
	restored, err := cell.CommanderCellFactory{}.Restore(commander.ID(), commander.CellGroupID(), commander.Workspace(), string(commander.Status()), version)
	if err != nil {
		panic(err)
	}
	return restored
}

func targetWithVersion(target cell.TargetCell, version uint64) cell.TargetCell {
	var source *cell.Source
	if value, ok := target.Source(); ok {
		source = &value
	}
	restored, err := cell.TargetCellFactory{}.Restore(target.ID(), target.CellGroupID(), target.Name(), source, target.Containers(), version)
	if err != nil {
		panic(err)
	}
	return restored
}

func dependencyWithVersion(dependency cell.DependencyCell, version uint64) cell.DependencyCell {
	restored, err := cell.DependencyCellFactory{}.Restore(dependency.ID(), dependency.CellGroupID(), dependency.Name(), dependency.Container(), version)
	if err != nil {
		panic(err)
	}
	return restored
}

func copyCellSet(set CellSet) CellSet {
	copied := NewCellSet(set.Groups, set.Commanders, set.Targets, set.Dependencies)
	copied.Tickets = append([]ticket.DevelopmentTicket(nil), set.Tickets...)
	copied.QueueEntries = append([]queue.QueueEntry(nil), set.QueueEntries...)
	copied.Plans = plan.Plans{Version: set.Plans.Version}
	for _, item := range set.Plans.Items {
		item.Modify = append([]plan.WorkspacePath(nil), item.Modify...)
		item.Create = append([]plan.WorkspacePath(nil), item.Create...)
		copied.Plans.Items = append(copied.Plans.Items, item)
	}
	for _, rev := range set.Reviews {
		rev.PullRequests = append([]review.PullRequestRef(nil), rev.PullRequests...)
		copied.Reviews = append(copied.Reviews, rev)
	}
	return copied
}

func (f *fakePorts) Source(driver string) (SourcePort, error) {
	if driver != "git" {
		return nil, fmt.Errorf("unsupported source driver %q", driver)
	}
	f.calls = append(f.calls, "factory:source:"+driver)
	return f, nil
}

func (f *fakePorts) Container(driver string) (ContainerPort, error) {
	if driver != "none" && driver != "docker" {
		return nil, fmt.Errorf("unsupported container driver %q", driver)
	}
	f.calls = append(f.calls, "factory:container:"+driver)
	return f, nil
}

func (f *fakePorts) Workspace(driver string) (WorkspacePort, error) {
	if driver != "tmux" {
		return nil, fmt.Errorf("unsupported session driver %q", driver)
	}
	f.calls = append(f.calls, "factory:workspace:"+driver)
	return f, nil
}

func (f *fakePorts) CreateSource(_ context.Context, resource cell.SourceResource) error {
	f.calls = append(f.calls, "source:create")
	f.createdSources = append(f.createdSources, resource)
	return f.createSourceErr
}
func (f *fakePorts) CleanSource(_ context.Context, resource cell.SourceResource) error {
	f.calls = append(f.calls, "source:clean")
	f.cleanedSources = append(f.cleanedSources, resource)
	return f.cleanSourceErr
}
func (f *fakePorts) CopyWorkspaceFiles(_ context.Context, cellDirectory string, paths []string) error {
	f.calls = append(f.calls, "celldir:copy")
	f.cellDirectories = append(f.cellDirectories, cellDirectory)
	f.copiedPaths = append(f.copiedPaths, paths...)
	return f.copyErr
}
func (f *fakePorts) RemoveCellDirectory(_ context.Context, cellDirectory string) error {
	f.calls = append(f.calls, "celldir:remove")
	f.cellDirectories = append(f.cellDirectories, cellDirectory)
	return nil
}
func (f *fakePorts) CreateContainers(_ context.Context, resources cell.ContainerResources) (map[string][]string, error) {
	f.calls = append(f.calls, "containers:create")
	f.containerResources = resources
	networks := make(map[string][]string, len(resources.Items()))
	for _, item := range resources.Items() {
		networks[item.Name()] = []string{"original_default"}
	}
	return networks, nil
}
func (f *fakePorts) CleanContainers(context.Context, cell.ContainerResources) error {
	f.calls = append(f.calls, "containers:clean")
	return nil
}
func (f *fakePorts) CreateWorkspace(_ context.Context, resource cell.WorkspaceResource) error {
	f.calls = append(f.calls, "workspace:create")
	f.workspaceResource = resource
	return f.createWorkspaceErr
}
func (f *fakePorts) CleanWorkspace(_ context.Context, resource cell.WorkspaceResource) error {
	f.calls = append(f.calls, "workspace:clean")
	f.workspaceResource = resource
	return nil
}
func (f *fakePorts) EnterCommand(_ context.Context, resource cell.WorkspaceResource) (*exec.Cmd, error) {
	f.calls = append(f.calls, "workspace:enter-command:"+resource.CellName())
	f.workspaceResource = resource
	return exec.Command("tmux", "switch-client", "-t", resource.Name()), nil
}
func (f *fakePorts) EnterWorkspace(_ context.Context, resource cell.WorkspaceResource) error {
	f.calls = append(f.calls, "workspace:enter:"+resource.CellName())
	return nil
}
func (f *fakePorts) EnterRootWorkspace(_ context.Context, projectName string) error {
	f.calls = append(f.calls, "workspace:enter-root:"+projectName)
	return nil
}
func (f *fakePorts) ExitWorkspace(context.Context) error {
	f.calls = append(f.calls, "workspace:exit")
	return nil
}

type sequenceIDGenerator struct{ next int }

func (g *sequenceIDGenerator) NewID() string {
	g.next++
	return fmt.Sprintf("cell-%d", g.next)
}

func newUsecaseTestCell(t *testing.T, id string, issue string, templateName string) (cell.CellGroup, cell.CommanderCell) {
	t.Helper()
	group, err := cell.CellGroupFactory{}.Restore("group-"+id, "ticket-"+id, issue, "myapp", templateName, "git", "none", "none", "ready", "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := cell.NewWorkspace("tmux", nil)
	if err != nil {
		t.Fatal(err)
	}
	commander, err := cell.CommanderCellFactory{}.Restore(id, group.ID(), workspace, "ready", 1)
	if err != nil {
		t.Fatal(err)
	}
	return group, commander
}

func addUsecaseSourceTarget(t *testing.T, set *CellSet, groupID string) {
	t.Helper()
	source, err := cell.NewSource(".", "main", "feat/123")
	if err != nil {
		t.Fatal(err)
	}
	target, err := cell.TargetCellFactory{}.Restore("target-"+groupID, groupID, "repository", &source, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	set.Targets = append(set.Targets, target)
}

func newUsecaseCellSet(t *testing.T, cells ...[3]string) CellSet {
	t.Helper()
	set := NewCellSet(nil, nil, nil, nil)
	for _, triple := range cells {
		group, commander := newUsecaseTestCell(t, triple[0], triple[1], triple[2])
		implementing, err := ticket.DevelopmentTicketFactory{}.Restore(group.TicketID(), triple[1], "title of "+triple[1], string(ticket.Implementing), 1)
		if err != nil {
			t.Fatal(err)
		}
		set.Groups = append(set.Groups, group)
		set.Commanders = append(set.Commanders, commander)
		set.Tickets = append(set.Tickets, implementing)
	}
	return set
}

func (f *fakePorts) ticketOf(t *testing.T, issue string) ticket.DevelopmentTicket {
	t.Helper()
	for i := len(f.cells.Tickets) - 1; i >= 0; i-- {
		if f.cells.Tickets[i].Issue == issue {
			return f.cells.Tickets[i]
		}
	}
	t.Fatalf("ticket of issue %s not found in %#v", issue, f.cells.Tickets)
	return ticket.DevelopmentTicket{}
}

func (f *fakePorts) setTicketStatus(t *testing.T, issue string, status ticket.TicketStatus) {
	t.Helper()
	for i := range f.cells.Tickets {
		if f.cells.Tickets[i].Issue == issue {
			f.cells.Tickets[i].Status = status
			return
		}
	}
	t.Fatalf("ticket of issue %s not found", issue)
}

func TestCellGroupsPreserveTemplateLinksAndCleanOnlySelectedGroup(t *testing.T) {
	ctx := context.Background()
	ports := newFakePorts()
	source, _ := template.NewSourceTemplate(".", "main")
	app, _ := template.NewContainerTemplate("app", template.Target, nil, nil)
	api, _ := template.NewTargetCellSpec("api", &source, []template.ContainerTemplate{app})
	web, _ := template.NewTargetCellSpec("web", &source, nil)
	database, _ := template.NewDependencyCellSpec("database")
	window, _ := template.NewWindow("agent", "codex {{.Command}}")
	spec, err := template.NewCommanderCellSpec("workspace", template.NewWorkspaceTemplate([]template.Window{window}))
	if err != nil {
		t.Fatal(err)
	}
	tmpl, _ := template.NewUnresolvedTemplate("feat", &spec, []template.TargetCellSpec{api, web}, []template.DependencyCellSpec{database})
	ports.config, err = template.NewTemplates("myapp", []template.Template{tmpl}, template.Tmux, template.Docker, template.Git, template.NoNotification, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	fork := newForkCellUseCase(ports)
	fork.IDs = id.RandomGenerator{}
	first, err := fork.Execute(ctx, ForkCellInput{Issue: "118", Template: "feat", Command: "implement 118"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := fork.Execute(ctx, ForkCellInput{Issue: "119", Template: "feat"})
	if err != nil {
		t.Fatal(err)
	}
	firstGroup := ports.groupOf(t, first)
	targets, dependencies := cell.SelectCellGroupMembersService(first.CellGroupID(), ports.cells.Targets, ports.cells.Dependencies)
	if first.CellGroupID() == first.ID() || first.CellGroupID() == second.CellGroupID() || len(targets) != 2 || len(dependencies) != 1 {
		t.Fatalf("invalid grouping: %#v, %#v", first, ports.cells)
	}
	if cell.BuildWorkspaceResourceService(firstGroup, first, targets).DisplayLabel() != "118" || first.Workspace().Windows()[0].Command() != "codex implement 118" || firstGroup.Creation().Status() != cell.CreationReady {
		t.Fatalf("commands/status/label not preserved: %#v / %#v", first, firstGroup)
	}
	clean := CleanCellUseCase{Cells: ports, SourceFactory: ports, CellDirectory: ports, ContainerFactory: ports, WorkspaceFactory: ports}
	if err := clean.Execute(ctx, CleanCellInput{Cell: first.CellGroupID()}); err != nil {
		t.Fatal(err)
	}
	if len(ports.cells.Groups) != 1 || len(ports.cells.Commanders) != 1 || ports.cells.Commanders[0].ID() != second.ID() || len(ports.cells.Targets) != 2 || len(ports.cells.Dependencies) != 1 {
		t.Fatalf("wrong group deleted: %#v", ports.cells)
	}
	if len(ports.cleanedSources) != 1 || ports.cleanedSources[0].WorktreePath() != ".paracell/cells/118" {
		t.Fatalf("cleaned sources: %#v", ports.cleanedSources)
	}
	if got := ports.cellDirectories; !reflect.DeepEqual(got, []string{".paracell/cells/118"}) {
		t.Fatalf("removed cell directories = %#v", got)
	}
}

func TestCleanCellはチケットが実装中かレビュー中のCellを消さない(t *testing.T) {
	for _, status := range []ticket.TicketStatus{ticket.Implementing, ticket.InReview} {
		ports := newFakePorts()
		ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "feat"})
		ports.setTicketStatus(t, "123", status)
		clean := CleanCellUseCase{Cells: ports, SourceFactory: ports, CellDirectory: ports, ContainerFactory: ports, WorkspaceFactory: ports}

		err := clean.Execute(context.Background(), CleanCellInput{Cell: "123"})

		if err == nil {
			t.Fatalf("a cell whose ticket is %s was cleaned", status)
		}
		if len(ports.cells.Groups) != 1 || len(ports.calls) != 0 {
			t.Fatalf("cells = %#v, calls = %#v", ports.cells, ports.calls)
		}
	}
}

func TestCleanCellはチケットが終端のCellを消しチケットは残す(t *testing.T) {
	for _, status := range []ticket.TicketStatus{ticket.Merged, ticket.Excluded} {
		ports := newFakePorts()
		ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "feat"})
		ports.setTicketStatus(t, "123", status)
		clean := CleanCellUseCase{Cells: ports, SourceFactory: ports, CellDirectory: ports, ContainerFactory: ports, WorkspaceFactory: ports}

		err := clean.Execute(context.Background(), CleanCellInput{Cell: "123"})

		if err != nil {
			t.Fatalf("%s: %v", status, err)
		}
		if len(ports.cells.Groups) != 0 || len(ports.cells.Tickets) != 1 || ports.cells.Tickets[0].Status != status {
			t.Fatalf("%s: cells = %#v", status, ports.cells)
		}
	}
}

func TestCleanCellはsyncからはマージ済みのチケットのCellだけを消す(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "feat"})
	ports.setTicketStatus(t, "123", ticket.Excluded)
	clean := CleanCellUseCase{Cells: ports, SourceFactory: ports, CellDirectory: ports, ContainerFactory: ports, WorkspaceFactory: ports}

	err := clean.Execute(context.Background(), CleanCellInput{Cell: "group-cell-1", BySync: true})

	if err == nil || !strings.Contains(err.Error(), "not cleaned by sync") {
		t.Fatalf("error = %v, want the not cleaned by sync error", err)
	}
	if len(ports.cells.Groups) != 1 || ports.saves != 0 || len(ports.calls) != 0 {
		t.Fatalf("sync cleaned an excluded cell: groups = %d, saves = %d, calls = %#v", len(ports.cells.Groups), ports.saves, ports.calls)
	}
}

func TestCleanCellは見つからないCellを伝える(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "feat"})
	ports.setTicketStatus(t, "123", ticket.Merged)
	clean := CleanCellUseCase{Cells: ports, SourceFactory: ports, CellDirectory: ports, ContainerFactory: ports, WorkspaceFactory: ports}
	for _, identifier := range []string{"missing", "cell-1"} {
		if err := clean.Execute(context.Background(), CleanCellInput{Cell: identifier}); err == nil || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("Clean(%q) error = %v", identifier, err)
		}
	}
	if len(ports.cells.Groups) != 1 || len(ports.calls) != 0 {
		t.Fatalf("cells = %#v, calls = %#v", ports.cells, ports.calls)
	}
}

func newMultiSourcePorts(t *testing.T, workspaceCopy []string) *fakePorts {
	t.Helper()
	ports := newFakePorts()
	var targets []template.TargetCellSpec
	for name, path := range map[string]string{"api": "services/api", "root": ".", "web": "web"} {
		source, err := template.NewSourceTemplate(path, "main")
		if err != nil {
			t.Fatal(err)
		}
		target, err := template.NewTargetCellSpec(name, &source, nil)
		if err != nil {
			t.Fatal(err)
		}
		targets = append(targets, target)
	}
	commander, _ := template.NewCommanderCellSpec("workspace", template.NewWorkspaceTemplate(nil))
	tmpl, err := template.NewUnresolvedTemplate("feat", &commander, targets, nil)
	if err != nil {
		t.Fatal(err)
	}
	ports.config, err = template.NewTemplates("myapp", []template.Template{tmpl}, template.Tmux, template.None, template.Git, template.NoNotification, nil, workspaceCopy)
	if err != nil {
		t.Fatal(err)
	}
	return ports
}

func TestForkCellは浅いSourcePathから順にWorktreeを作り最後にワークスペースのファイルをコピーする(t *testing.T) {
	ports := newMultiSourcePorts(t, []string{".claude/", ".env.local"})
	if _, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat"}); err != nil {
		t.Fatal(err)
	}
	var worktrees []string
	for _, resource := range ports.createdSources {
		worktrees = append(worktrees, resource.WorktreePath())
	}
	if want := []string{".paracell/cells/42", ".paracell/cells/42/web", ".paracell/cells/42/services/api"}; !reflect.DeepEqual(worktrees, want) {
		t.Fatalf("worktrees = %v, want %v", worktrees, want)
	}
	wantCalls := []string{"factory:source:git", "factory:container:none", "factory:workspace:tmux", "source:create", "source:create", "source:create", "celldir:copy", "containers:create", "workspace:create"}
	if !reflect.DeepEqual(ports.calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", ports.calls, wantCalls)
	}
	if !reflect.DeepEqual(ports.copiedPaths, []string{".claude", ".env.local"}) || !reflect.DeepEqual(ports.cellDirectories, []string{".paracell/cells/42"}) {
		t.Fatalf("copied %v into %v", ports.copiedPaths, ports.cellDirectories)
	}
}

func TestForkCellはコピーに失敗するとSourceステージで失敗する(t *testing.T) {
	ports := newMultiSourcePorts(t, []string{"missing"})
	ports.copyErr = errors.New(`workspace.copy path "missing" does not exist in the workspace`)
	_, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat"})
	if !errors.Is(err, ports.copyErr) {
		t.Fatalf("error = %v", err)
	}
	group := ports.cells.Groups[0]
	if group.Creation().Status() != cell.CreationFailed || group.Creation().FailedStage() != cell.CreationStageSource {
		t.Fatalf("group = %#v", group)
	}
}

func TestForkCellはsourceを持つTargetがなければコピーしない(t *testing.T) {
	ports := newFakePorts()
	commander, _ := template.NewCommanderCellSpec("workspace", template.NewWorkspaceTemplate(nil))
	tmpl, _ := template.NewUnresolvedTemplate("requirements", &commander, nil, nil)
	ports.config, _ = template.NewTemplates("myapp", []template.Template{tmpl}, template.Tmux, template.None, template.Git, template.NoNotification, nil, []string{".claude"})
	if _, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "requirements"}); err != nil {
		t.Fatal(err)
	}
	for _, call := range ports.calls {
		if strings.HasPrefix(call, "celldir:") {
			t.Fatalf("calls = %#v", ports.calls)
		}
	}
}

func TestCleanCellは深いWorktreeから消してからCellのディレクトリを消す(t *testing.T) {
	ports := newMultiSourcePorts(t, nil)
	forked, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat"})
	if err != nil {
		t.Fatal(err)
	}
	ports.calls = nil
	clean := CleanCellUseCase{Cells: ports, SourceFactory: ports, CellDirectory: ports, ContainerFactory: ports, WorkspaceFactory: ports}
	if err := clean.Execute(context.Background(), CleanCellInput{Cell: ports.groupOf(t, forked).Name()}); err != nil {
		t.Fatal(err)
	}
	var worktrees []string
	for _, resource := range ports.cleanedSources {
		worktrees = append(worktrees, resource.WorktreePath())
	}
	if want := []string{".paracell/cells/42/services/api", ".paracell/cells/42/web", ".paracell/cells/42"}; !reflect.DeepEqual(worktrees, want) {
		t.Fatalf("cleaned worktrees = %v, want %v", worktrees, want)
	}
	if got := ports.calls[len(ports.calls)-1]; got != "celldir:remove" {
		t.Fatalf("calls = %#v", ports.calls)
	}
}

func TestCleanCellはWorktreeを消せなければCellのディレクトリを残す(t *testing.T) {
	ports := newMultiSourcePorts(t, nil)
	forked, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat"})
	if err != nil {
		t.Fatal(err)
	}
	ports.calls = nil
	ports.cleanSourceErr = errors.New("worktree contains modified files")
	clean := CleanCellUseCase{Cells: ports, SourceFactory: ports, CellDirectory: ports, ContainerFactory: ports, WorkspaceFactory: ports}
	if err := clean.Execute(context.Background(), CleanCellInput{Cell: ports.groupOf(t, forked).Name()}); !errors.Is(err, ports.cleanSourceErr) {
		t.Fatalf("error = %v", err)
	}
	for _, call := range ports.calls {
		if call == "celldir:remove" {
			t.Fatalf("cell directory was removed: %#v", ports.calls)
		}
	}
	if len(ports.cells.Groups) != 1 {
		t.Fatalf("cell state was removed: %#v", ports.cells.Groups)
	}
}

func newContainerTemplatePorts(t *testing.T, containers ...string) *fakePorts {
	t.Helper()
	ports := newFakePorts()
	var items []template.ContainerTemplate
	for _, name := range containers {
		item, err := template.NewContainerTemplate(name, template.Target, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	source, err := template.NewSourceTemplate(".", "main")
	if err != nil {
		t.Fatal(err)
	}
	target, err := template.NewTargetCellSpec("api", &source, items)
	if err != nil {
		t.Fatal(err)
	}
	commander, err := template.NewCommanderCellSpec("workspace", template.NewWorkspaceTemplate(nil))
	if err != nil {
		t.Fatal(err)
	}
	tmpl, err := template.NewUnresolvedTemplate("feat", &commander, []template.TargetCellSpec{target}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ports.config, err = template.NewTemplates("myapp", []template.Template{tmpl}, template.Tmux, template.Docker, template.Git, template.NoNotification, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ports.createWorkspaceErr = errors.New("workspace failed")
	return ports
}

func TestForkCellはWorkspace作成に失敗するとコンテナリソースがあるときだけコンテナを片付ける(t *testing.T) {
	withContainers := newContainerTemplatePorts(t, "app")
	withoutContainers := newContainerTemplatePorts(t)

	_, withErr := newForkCellUseCase(withContainers).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat"})
	_, withoutErr := newForkCellUseCase(withoutContainers).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat"})

	if !errors.Is(withErr, withContainers.createWorkspaceErr) || !errors.Is(withoutErr, withoutContainers.createWorkspaceErr) {
		t.Fatalf("errors = %v / %v", withErr, withoutErr)
	}
	if got := withContainers.calls[len(withContainers.calls)-1]; got != "containers:clean" {
		t.Fatalf("calls with containers = %#v", withContainers.calls)
	}
	for _, call := range withoutContainers.calls {
		if call == "containers:clean" {
			t.Fatalf("calls without containers = %#v", withoutContainers.calls)
		}
	}
}

func TestForkCellはコンテナのネットワークをTargetCellに記録して保存する(t *testing.T) {
	ports := newContainerTemplatePorts(t, "app")
	ports.createWorkspaceErr = nil

	if _, err := newForkCellUseCase(ports).Execute(context.Background(), ForkCellInput{Issue: "42", Template: "feat"}); err != nil {
		t.Fatal(err)
	}

	container := ports.cells.Targets[0].Containers()[0]
	if !reflect.DeepEqual(container.Network(), []string{"original_default"}) || ports.cells.Targets[0].Version() != 2 {
		t.Fatalf("target = %#v", ports.cells.Targets[0])
	}
}

func TestCleanCell_AC4_未知のdriver名を持つCellをCell名とdriverが分かるエラーにし何も消さない(t *testing.T) {
	for name, drivers := range map[string][3]string{
		"source":    {"svn", "none", "tmux"},
		"container": {"git", "podman", "tmux"},
		"session":   {"git", "none", "screen"},
	} {
		t.Run(name, func(t *testing.T) {
			ports := newFakePorts()
			ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "feat"})
			ports.setTicketStatus(t, "123", ticket.Merged)
			group, err := cell.CellGroupFactory{}.Restore("group-cell-1", "ticket-cell-1", "123", "myapp", "feat", drivers[0], drivers[1], "none", "ready", "", "", 1)
			if err != nil {
				t.Fatal(err)
			}
			ports.cells.Groups[0] = group
			workspace, err := cell.NewWorkspace(drivers[2], nil)
			if err != nil {
				t.Fatal(err)
			}
			ports.cells.Commanders[0], err = cell.CommanderCellFactory{}.Restore("cell-1", group.ID(), workspace, "ready", 1)
			if err != nil {
				t.Fatal(err)
			}

			err = newCleanCellUseCase(ports).Execute(context.Background(), CleanCellInput{Cell: "123"})

			want := fmt.Sprintf(`cell 123: unsupported %s driver`, name)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want %q", err, want)
			}
			if len(ports.cells.Groups) != 1 || ports.saves != 0 {
				t.Fatalf("groups = %d, saves = %d", len(ports.cells.Groups), ports.saves)
			}
			for _, call := range ports.calls {
				if !strings.HasPrefix(call, "factory:") {
					t.Fatalf("calls = %#v", ports.calls)
				}
			}
		})
	}
}

func TestCleanCellはsourceを持つTargetがあるCellのWorkspaceをCellのディレクトリのリソースで消す(t *testing.T) {
	ports := newFakePorts()
	ports.cells = newUsecaseCellSet(t, [3]string{"cell-1", "123", "feat"})
	addUsecaseSourceTarget(t, &ports.cells, "group-cell-1")
	ports.setTicketStatus(t, "123", ticket.Merged)

	err := newCleanCellUseCase(ports).Execute(context.Background(), CleanCellInput{Cell: "123"})

	if err != nil {
		t.Fatal(err)
	}
	if got := ports.workspaceResource.WorkingDirectory(); got != ".paracell/cells/123" {
		t.Fatalf("WorkingDirectory = %q, want .paracell/cells/123", got)
	}
}
