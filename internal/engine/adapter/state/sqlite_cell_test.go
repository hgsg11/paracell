package state

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/usecase"
)

func newTestAdapter(t *testing.T) SQLiteCellAdapter {
	t.Helper()
	return NewSQLiteCellAdapter(filepath.Join(t.TempDir(), "state.db"))
}

func persistedTestCell(t *testing.T, groupID string, commanderID string, issue string) (cell.CellGroup, cell.CommanderCell) {
	t.Helper()
	return persistedTicketCell(t, groupID, commanderID, issue, "")
}

func persistedTicketCell(t *testing.T, groupID string, commanderID string, issue string, ticketID string) (cell.CellGroup, cell.CommanderCell) {
	t.Helper()
	group, err := cell.NewCellGroup(groupID, issue, "sample", "feat", "git", "docker", "none", ticketID)
	if err != nil {
		t.Fatal(err)
	}
	window, err := cell.NewWorkspaceWindow("agent", "codex implement")
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := cell.NewWorkspace("tmux", []cell.WorkspaceWindow{window})
	if err != nil {
		t.Fatal(err)
	}
	commander, err := cell.NewCommanderCell(commanderID, group.ID(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	return group, commander
}

func newTestTarget(t *testing.T, id string, groupID string, network ...string) cell.TargetCell {
	t.Helper()
	source, err := cell.NewSource(".", "main", "feat/42")
	if err != nil {
		t.Fatal(err)
	}
	web, err := cell.NewContainer(network, "web")
	if err != nil {
		t.Fatal(err)
	}
	target, err := cell.NewTargetCell(id, groupID, "api", &source, []cell.Container{web})
	if err != nil {
		t.Fatal(err)
	}
	return target
}

func newTestDependency(t *testing.T, id string, groupID string, network ...string) cell.DependencyCell {
	t.Helper()
	postgres, err := cell.NewContainer(network, "postgres")
	if err != nil {
		t.Fatal(err)
	}
	dependency, err := cell.NewDependencyCell(id, groupID, "database", postgres)
	if err != nil {
		t.Fatal(err)
	}
	return dependency
}

func saveFullTestCell(t *testing.T, adapter SQLiteCellAdapter) {
	t.Helper()
	group, commander := persistedTestCell(t, "group-id", "id", "42")
	set := usecase.NewCellSet([]cell.CellGroup{group}, []cell.CommanderCell{commander},
		[]cell.TargetCell{newTestTarget(t, "api", group.ID(), "net")}, []cell.DependencyCell{newTestDependency(t, "db", group.ID(), "net")})
	if err := adapter.UpdateCells(context.Background(), func(usecase.CellSet) (usecase.CellSet, error) { return set, nil }); err != nil {
		t.Fatal(err)
	}
}

func storedVersion(t *testing.T, adapter SQLiteCellAdapter, table string, id string) uint64 {
	t.Helper()
	db, err := adapter.open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version uint64
	if err := db.QueryRowContext(context.Background(), "SELECT version FROM "+table+" WHERE id = ?", id).Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func TestSQLiteStateはCell4種を別々のテーブルに保存し読み込みで同じ値と版1を戻す(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	group, commander := persistedTestCell(t, "group-id", "id", "42")
	group.FailCreation(cell.CreationStageContainers, errors.New("docker failed"))
	commander.MarkPending()
	target := newTestTarget(t, "api", group.ID(), "net")
	dependency := newTestDependency(t, "db", group.ID(), "net")
	set := usecase.NewCellSet([]cell.CellGroup{group}, []cell.CommanderCell{commander}, []cell.TargetCell{target}, []cell.DependencyCell{dependency})

	if err := adapter.UpdateCells(ctx, func(usecase.CellSet) (usecase.CellSet, error) { return set, nil }); err != nil {
		t.Fatal(err)
	}
	got, err := adapter.LoadCells(ctx)

	if err != nil {
		t.Fatal(err)
	}
	wantGroup, err := cell.CellGroupFactory{}.Restore("group-id", "", "42", "sample", "feat", "git", "docker", "none", "failed", "containers", "docker failed", 1)
	if err != nil {
		t.Fatal(err)
	}
	wantCommander, err := cell.CommanderCellFactory{}.Restore("id", "group-id", commander.Workspace(), "pending", 1)
	if err != nil {
		t.Fatal(err)
	}
	source, _ := target.Source()
	wantTarget, err := cell.TargetCellFactory{}.Restore("api", "group-id", "api", &source, target.Containers(), 1)
	if err != nil {
		t.Fatal(err)
	}
	wantDependency, err := cell.DependencyCellFactory{}.Restore("db", "group-id", "database", dependency.Container(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Groups, []cell.CellGroup{wantGroup}) || !reflect.DeepEqual(got.Commanders, []cell.CommanderCell{wantCommander}) {
		t.Fatalf("got %#v / %#v", got.Groups, got.Commanders)
	}
	if !reflect.DeepEqual(got.Targets, []cell.TargetCell{wantTarget}) || !reflect.DeepEqual(got.Dependencies, []cell.DependencyCell{wantDependency}) {
		t.Fatalf("members = %#v / %#v", got.Targets, got.Dependencies)
	}
}

func TestSQLiteStateは変わった集約の版だけを1進め読み込みと変更なしでは進めない(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	saveFullTestCell(t, adapter)

	if _, err := adapter.LoadCells(ctx); err != nil {
		t.Fatal(err)
	}
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) { return set, nil }); err != nil {
		t.Fatal(err)
	}
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Commanders[0].MarkPending()
		set.Targets[0].RecordNetworks(map[string][]string{"web": {"cell-42"}})
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}

	for _, check := range []struct {
		table string
		id    string
		want  uint64
	}{{"cell_groups", "group-id", 1}, {"commander_cells", "id", 2}, {"target_cells", "api", 2}, {"dependency_cells", "db", 1}} {
		if got := storedVersion(t, adapter, check.table, check.id); got != check.want {
			t.Errorf("%s %s version = %d, want %d", check.table, check.id, got, check.want)
		}
	}
	got, err := adapter.LoadCells(ctx)
	if err != nil || got.Commanders[0].Status() != cell.Pending || got.Targets[0].Containers()[0].Network()[0] != "cell-42" {
		t.Fatalf("got = %#v, %v", got, err)
	}
}

func TestSQLiteState_AC3_4つの集約それぞれで古い版の書き込みをErrVersionConflictで拒否しDBを変えない(t *testing.T) {
	cases := map[string]func(stale usecase.CellSet, set *usecase.CellSet){
		"CellGroup": func(stale usecase.CellSet, set *usecase.CellSet) {
			set.Groups[0] = stale.Groups[0]
			set.Groups[0].FailCreation(cell.CreationStageSource, errors.New("stale"))
		},
		"CommanderCell": func(stale usecase.CellSet, set *usecase.CellSet) {
			set.Commanders[0] = stale.Commanders[0]
			set.Commanders[0].MarkReady()
		},
		"TargetCell": func(stale usecase.CellSet, set *usecase.CellSet) {
			set.Targets[0] = stale.Targets[0]
			set.Targets[0].RecordNetworks(map[string][]string{"web": {"stale"}})
		},
		"DependencyCell": func(stale usecase.CellSet, set *usecase.CellSet) {
			set.Dependencies[0] = stale.Dependencies[0]
			set.Dependencies[0].RecordNetworks([]string{"stale"})
		},
	}
	for name, overwrite := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			adapter := newTestAdapter(t)
			saveFullTestCell(t, adapter)
			stale, err := adapter.LoadCells(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
				set.Groups[0].FailCreation(cell.CreationStageSource, errors.New("updated"))
				set.Commanders[0].MarkPending()
				set.Targets[0].RecordNetworks(map[string][]string{"web": {"updated"}})
				set.Dependencies[0].RecordNetworks([]string{"updated"})
				return set, nil
			}); err != nil {
				t.Fatal(err)
			}

			err = adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
				overwrite(stale, &set)
				return set, nil
			})

			if !errors.Is(err, domain.ErrVersionConflict) {
				t.Fatalf("error = %v", err)
			}
			got, err := adapter.LoadCells(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if got.Groups[0].Creation().LastError() != "updated" || got.Commanders[0].Status() != cell.Pending ||
				got.Targets[0].Containers()[0].Network()[0] != "updated" || got.Dependencies[0].Container().Network()[0] != "updated" {
				t.Fatalf("state changed after conflict: %#v", got)
			}
			for _, version := range []uint64{got.Groups[0].Version(), got.Commanders[0].Version(), got.Targets[0].Version(), got.Dependencies[0].Version()} {
				if version != 2 {
					t.Fatalf("versions changed after conflict: %#v", got)
				}
			}
		})
	}
}

func TestSQLiteStateは4つの集約それぞれで版を持つ新しい集約の追加を拒否しDBを変えない(t *testing.T) {
	cases := map[string]func(t *testing.T, set *usecase.CellSet){
		"CellGroup": func(t *testing.T, set *usecase.CellSet) {
			group := set.Groups[0]
			restored, err := cell.CellGroupFactory{}.Restore(group.ID(), group.TicketID(), group.Issue(), group.Project(), group.Template(), group.SourceDriver(), group.ContainerDriver(), group.NotificationDriver(), "ready", "", "", 3)
			if err != nil {
				t.Fatal(err)
			}
			set.Groups[0] = restored
		},
		"CommanderCell": func(t *testing.T, set *usecase.CellSet) {
			commander := set.Commanders[0]
			restored, err := cell.CommanderCellFactory{}.Restore(commander.ID(), commander.CellGroupID(), commander.Workspace(), "ready", 3)
			if err != nil {
				t.Fatal(err)
			}
			set.Commanders[0] = restored
		},
		"TargetCell": func(t *testing.T, set *usecase.CellSet) {
			target := set.Targets[0]
			source, _ := target.Source()
			restored, err := cell.TargetCellFactory{}.Restore(target.ID(), target.CellGroupID(), target.Name(), &source, target.Containers(), 3)
			if err != nil {
				t.Fatal(err)
			}
			set.Targets[0] = restored
		},
		"DependencyCell": func(t *testing.T, set *usecase.CellSet) {
			dependency := set.Dependencies[0]
			restored, err := cell.DependencyCellFactory{}.Restore(dependency.ID(), dependency.CellGroupID(), dependency.Name(), dependency.Container(), 3)
			if err != nil {
				t.Fatal(err)
			}
			set.Dependencies[0] = restored
		},
	}
	for name, restore := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			adapter := newTestAdapter(t)
			group, commander := persistedTestCell(t, "group-id", "id", "42")
			set := usecase.NewCellSet([]cell.CellGroup{group}, []cell.CommanderCell{commander},
				[]cell.TargetCell{newTestTarget(t, "api", group.ID(), "net")}, []cell.DependencyCell{newTestDependency(t, "db", group.ID(), "net")})
			restore(t, &set)

			err := adapter.UpdateCells(ctx, func(usecase.CellSet) (usecase.CellSet, error) { return set, nil })

			if err == nil || !strings.Contains(err.Error(), "must not have a version") {
				t.Fatalf("error = %v", err)
			}
			got, err := adapter.LoadCells(ctx)
			if err != nil || len(got.Groups)+len(got.Commanders)+len(got.Targets)+len(got.Dependencies) != 0 {
				t.Fatalf("got = %#v, %v", got, err)
			}
		})
	}
}

func TestSQLiteStateは途中で失敗した更新をすべて取り消す(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	firstGroup, first := persistedTestCell(t, "group-1", "commander-1", "42")
	secondGroup, second := persistedTestCell(t, "group-2", "commander-2", "43")
	if err := adapter.SaveCells(ctx, []cell.CellGroup{firstGroup, secondGroup}, []cell.CommanderCell{first, second}); err != nil {
		t.Fatal(err)
	}
	stale, err := adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Commanders[1].MarkPending()
		return set, nil
	}); err != nil {
		t.Fatal(err)
	}

	err = adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Groups[0].FailCreation(cell.CreationStageSource, errors.New("first"))
		set.Commanders[1] = stale.Commanders[1]
		set.Commanders[1].MarkReady()
		return set, nil
	})

	if !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("error = %v", err)
	}
	got, err := adapter.LoadCells(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Groups[0].Creation().LastError() != "" || got.Groups[0].Version() != 1 || got.Commanders[1].Status() != cell.Pending {
		t.Fatalf("partial update persisted: %#v", got)
	}
}

func TestSQLiteStateはCellGroupを消すとそのCellだけを消し一覧の順を保つ(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	firstGroup, first := persistedTestCell(t, "group-1", "commander-1", "42")
	secondGroup, second := persistedTestCell(t, "group-2", "commander-2", "43")
	set := usecase.NewCellSet([]cell.CellGroup{firstGroup, secondGroup}, []cell.CommanderCell{first, second},
		[]cell.TargetCell{newTestTarget(t, "api-1", "group-1"), newTestTarget(t, "api-2", "group-2")},
		[]cell.DependencyCell{newTestDependency(t, "db-1", "group-1"), newTestDependency(t, "db-2", "group-2")})
	if err := adapter.UpdateCells(ctx, func(usecase.CellSet) (usecase.CellSet, error) { return set, nil }); err != nil {
		t.Fatal(err)
	}

	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		return usecase.NewCellSet(set.Groups[1:], set.Commanders[1:], set.Targets[1:], set.Dependencies[1:]), nil
	}); err != nil {
		t.Fatal(err)
	}
	thirdGroup, third := persistedTestCell(t, "group-3", "commander-3", "44")
	if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		return usecase.NewCellSet(append(set.Groups, thirdGroup), append(set.Commanders, third), set.Targets, set.Dependencies), nil
	}); err != nil {
		t.Fatal(err)
	}

	got, err := adapter.LoadCells(ctx)
	if err != nil || len(got.Groups) != 2 || got.Groups[0].ID() != "group-2" || got.Groups[1].ID() != "group-3" {
		t.Fatalf("groups = %#v, %v", got.Groups, err)
	}
	if len(got.Targets) != 1 || got.Targets[0].ID() != "api-2" || len(got.Dependencies) != 1 || got.Dependencies[0].ID() != "db-2" {
		t.Fatalf("members = %#v / %#v", got.Targets, got.Dependencies)
	}
}

func TestUpdateCellsは整合しないCellSetを拒否する(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	saveFullTestCell(t, adapter)
	otherGroup, otherCommander := persistedTestCell(t, "other-group", "other", "43")
	_, sameGroupCommander := persistedTestCell(t, "group-id", "other", "43")
	cases := map[string]func(usecase.CellSet) usecase.CellSet{
		"CommanderCell with unknown CellGroup": func(set usecase.CellSet) usecase.CellSet {
			set.Commanders = append(set.Commanders, otherCommander)
			return set
		},
		"TargetCell with unknown CellGroup": func(set usecase.CellSet) usecase.CellSet {
			set.Targets = append(set.Targets, newTestTarget(t, "other-api", "missing"))
			return set
		},
		"DependencyCell with unknown CellGroup": func(set usecase.CellSet) usecase.CellSet {
			set.Dependencies = append(set.Dependencies, newTestDependency(t, "other-db", "missing"))
			return set
		},
		"two CommanderCells in one CellGroup": func(set usecase.CellSet) usecase.CellSet {
			set.Commanders = append(set.Commanders, sameGroupCommander)
			return set
		},
		"CellGroup without CommanderCell": func(set usecase.CellSet) usecase.CellSet {
			set.Groups = append(set.Groups, otherGroup)
			return set
		},
		"duplicate CellGroup id": func(set usecase.CellSet) usecase.CellSet {
			set.Groups = append(set.Groups, set.Groups[0])
			return set
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) { return change(set), nil }); err == nil {
				t.Fatal("inconsistent CellSet accepted")
			}
			got, err := adapter.LoadCells(ctx)
			if err != nil || len(got.Groups) != 1 || len(got.Commanders) != 1 || got.Commanders[0].Version() != 1 {
				t.Fatalf("state changed: %#v, %v", got, err)
			}
		})
	}
}

func TestUpdateCellsが拒否した変更は保存しない(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	saveFullTestCell(t, adapter)
	rejected := errors.New("reject")

	err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) {
		set.Groups[0].FailCreation(cell.CreationStageSource, errors.New("not saved"))
		return set, rejected
	})

	if !errors.Is(err, rejected) {
		t.Fatalf("error = %v", err)
	}
	got, err := adapter.LoadCells(ctx)
	if err != nil || got.Groups[0].Creation().LastError() != "" || got.Groups[0].Version() != 1 {
		t.Fatalf("rejected change persisted: %#v, %v", got, err)
	}
}

func TestSQLiteState_AC4_未知のdriver名を持つCellも読み込みと一覧で受け入れる(t *testing.T) {
	ctx := context.Background()
	adapter := newTestAdapter(t)
	saveFullTestCell(t, adapter)
	db, err := adapter.open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE cell_groups SET source_driver = 'svn', container_driver = 'podman', notification_driver = 'mail'"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE commander_cells SET workspace_driver = 'screen'"); err != nil {
		t.Fatal(err)
	}
	db.Close()

	set, loadErr := adapter.LoadCells(ctx)
	views, listErr := adapter.ListCellViews(ctx)

	if loadErr != nil || listErr != nil {
		t.Fatalf("load error = %v, list error = %v", loadErr, listErr)
	}
	if set.Groups[0].SourceDriver() != "svn" || set.Groups[0].ContainerDriver() != "podman" || set.Commanders[0].Workspace().Driver() != "screen" {
		t.Fatalf("drivers were not kept: %#v", set)
	}
	if len(views) != 1 || views[0].Name != "42" {
		t.Fatalf("views = %#v", views)
	}
}
