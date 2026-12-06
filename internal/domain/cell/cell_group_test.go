package cell

import (
	"errors"
	"reflect"
	"testing"
)

func newTestCellGroup(t *testing.T, issue string) CellGroup {
	t.Helper()
	group, err := NewCellGroup("group", issue, "My App", "feat", "git", "docker", "none", "")
	if err != nil {
		t.Fatal(err)
	}
	return group
}

func TestNewCellGroupは作成時のdriver名をそのまま持ち版0で作る(t *testing.T) {
	group, err := NewCellGroup("group", "118", "sample", "feat", "svn", "podman", "mail", "ticket-1")

	if err != nil {
		t.Fatal(err)
	}
	if group.SourceDriver() != "svn" || group.ContainerDriver() != "podman" || group.NotificationDriver() != "mail" {
		t.Fatalf("drivers = %q, %q, %q", group.SourceDriver(), group.ContainerDriver(), group.NotificationDriver())
	}
	if group.Version() != 0 || group.TicketID() != "ticket-1" || group.Creation() != NewCellCreation() {
		t.Fatalf("group = %#v", group)
	}
}

func TestNewCellGroupはIDとIssueとテンプレートとdriverを必須にする(t *testing.T) {
	cases := map[string][6]string{
		"id":           {"", "118", "feat", "git", "none", "none"},
		"issue":        {"group", "", "feat", "git", "none", "none"},
		"template":     {"group", "118", "", "git", "none", "none"},
		"source":       {"group", "118", "feat", "", "none", "none"},
		"container":    {"group", "118", "feat", "git", "", "none"},
		"notification": {"group", "118", "feat", "git", "none", ""},
	}
	for name, v := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := NewCellGroup(v[0], v[1], "sample", v[2], v[3], v[4], v[5], ""); err == nil {
				t.Fatal("missing value accepted")
			}
		})
	}
}

func TestCellGroupの作成状態は開始失敗完了で遷移する(t *testing.T) {
	group := newTestCellGroup(t, "118")
	group.BeginCreation()
	if group.Creation() != (CellCreation{status: CreationCreating}) {
		t.Fatalf("begin = %#v", group.Creation())
	}
	group.FailCreation(CreationStageContainers, errors.New("docker failed"))
	if group.Creation() != (CellCreation{status: CreationFailed, failedStage: CreationStageContainers, lastError: "docker failed"}) {
		t.Fatalf("fail = %#v", group.Creation())
	}
	group.FailCreation(CreationStageWorkspace, nil)
	if group.Creation() != (CellCreation{status: CreationFailed, failedStage: CreationStageWorkspace}) {
		t.Fatalf("fail without error = %#v", group.Creation())
	}
	group.FinishCreation()
	if group.Creation() != (CellCreation{status: CreationReady}) {
		t.Fatalf("finish = %#v", group.Creation())
	}
	group.FailCreation(CreationStageSource, errors.New("git failed"))
	group.BeginCreation()
	if group.Creation() != (CellCreation{status: CreationCreating}) {
		t.Fatalf("begin after failure kept the old failure: %#v", group.Creation())
	}
}

func TestCellGroupMatchesはIDとIssueとCell名だけを比べる(t *testing.T) {
	group := newTestCellGroup(t, "feat/118 api")
	for _, identifier := range []string{"group", "feat/118 api", "feat-118-api"} {
		if !group.Matches(identifier) {
			t.Fatalf("Matches(%q) = false", identifier)
		}
	}
	for _, identifier := range []string{"commander", "", "118", "feat"} {
		if group.Matches(identifier) {
			t.Fatalf("Matches(%q) = true", identifier)
		}
	}
}

func TestFindTicketGroupはチケットのCellGroupを探し空のチケットIDでは見つけない(t *testing.T) {
	withTicket, err := NewCellGroup("g1", "1", "app", "feat", "git", "none", "none", "t1")
	if err != nil {
		t.Fatal(err)
	}
	groups := []CellGroup{newTestCellGroup(t, "fork"), withTicket}

	found, ok := FindTicketGroup(groups, "t1")
	_, missing := FindTicketGroup(groups, "t2")
	_, emptyFound := FindTicketGroup(groups, "")

	if !ok || found.ID() != "g1" || missing || emptyFound {
		t.Fatalf("found = %q %v, missing = %v, emptyFound = %v", found.ID(), ok, missing, emptyFound)
	}
}

func TestCellGroupのリソース名は変更前と同じ値になる(t *testing.T) {
	group := newTestCellGroup(t, "feat/118 api")
	if got := group.Name(); got != "feat-118-api" {
		t.Fatalf("name = %q", got)
	}
	if got := group.ResourcePrefix(); got != "paracell-My-App-feat-118-api" {
		t.Fatalf("resource prefix = %q", got)
	}
	if got := group.WorkspaceName(); got != "My-App-feat-118-api" {
		t.Fatalf("workspace name = %q", got)
	}
	layout := BuildCellResourceLayoutService(group, []TargetCell{
		newLayoutTestTarget(t, "web app", ".", nil),
		newLayoutTestTarget(t, "///", ".paracell-unused", nil),
	})
	if got := layout.SourceWorktreePath("web app"); got != ".paracell/cells/feat-118-api" {
		t.Fatalf("source worktree path = %q", got)
	}
	if got := layout.SourceWorktreePath("///"); got != ".paracell/cells/feat-118-api/.paracell-unused" {
		t.Fatalf("nested source worktree path = %q", got)
	}
}

func TestNewCellNameはIssueだけから名前を作る(t *testing.T) {
	if got := NewCellName("feat/118 api"); got != "feat-118-api" {
		t.Fatalf("name = %q", got)
	}
}

func newTestWindow(t *testing.T, name string, command string) WorkspaceWindow {
	t.Helper()
	window, err := NewWorkspaceWindow(name, command)
	if err != nil {
		t.Fatal(err)
	}
	return window
}

func newTestWorkspace(t *testing.T, windows ...WorkspaceWindow) Workspace {
	t.Helper()
	workspace, err := NewWorkspace("tmux", windows)
	if err != nil {
		t.Fatal(err)
	}
	return workspace
}

func newTestCommander(t *testing.T, id string, groupID string, windows ...WorkspaceWindow) CommanderCell {
	t.Helper()
	commander, err := NewCommanderCell(id, groupID, newTestWorkspace(t, windows...))
	if err != nil {
		t.Fatal(err)
	}
	return commander
}

func TestBuildWorkspaceResourceServiceはsourceを持つTargetがあればCellのディレクトリで起動しCell名をラベルにする(t *testing.T) {
	group := newTestCellGroup(t, "118")
	window := newTestWindow(t, "agent", "codex")
	commander := newTestCommander(t, "commander", "group", window)

	resource := BuildWorkspaceResourceService(group, commander, []TargetCell{newLayoutTestTarget(t, "api", ".", nil)})

	want := NewWorkspaceResource("My-App-118", "118", "My App", "118", ".paracell/cells/118", []WorkspaceWindow{window})
	if !reflect.DeepEqual(resource, want) {
		t.Fatalf("resource = %#v, want %#v", resource, want)
	}
}

func TestBuildWorkspaceResourceServiceはsourceを持つTargetがなければプロジェクトのルートで起動する(t *testing.T) {
	group := newTestCellGroup(t, "118")
	commander := newTestCommander(t, "commander", "group")

	resource := BuildWorkspaceResourceService(group, commander, []TargetCell{newLayoutTestTarget(t, "db", "", []string{"postgres"})})

	if resource.WorkingDirectory() != "." {
		t.Fatalf("working directory = %q", resource.WorkingDirectory())
	}
}

func TestWorkspaceResourceのWindowsを書き換えてもCommanderCellに影響しない(t *testing.T) {
	group := newTestCellGroup(t, "118")
	commander := newTestCommander(t, "commander", "group", newTestWindow(t, "agent", "codex"))
	resource := BuildWorkspaceResourceService(group, commander, nil)

	windows := resource.Windows()
	windows[0] = newTestWindow(t, "changed", "changed")

	if got := commander.Workspace().Windows()[0].Name(); got != "agent" {
		t.Fatalf("commander window = %q", got)
	}
	if got := resource.Windows()[0].Name(); got != "agent" {
		t.Fatalf("resource window = %q", got)
	}
}

func TestWorkspaceResourceはprojectごとの専用socket名を返す(t *testing.T) {
	resource := NewWorkspaceResource("My-App-1", "1", "My App", "1", ".", nil)

	if got := resource.SocketName(); got != "paracell-My-App" {
		t.Fatalf("socket = %q", got)
	}
}
