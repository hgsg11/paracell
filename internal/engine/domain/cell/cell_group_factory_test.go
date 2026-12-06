package cell

import "testing"

func TestCellGroupFactoryRestoreは保存値と版からCellGroupを戻す(t *testing.T) {
	group, err := CellGroupFactory{}.Restore("group", "ticket-1", "118", "sample", "feat", "git", "docker", "tmux", "ready", "", "", 3)
	if err != nil {
		t.Fatal(err)
	}
	want := CellGroup{
		id: "group", ticketID: "ticket-1", issue: "118", project: "sample", templateName: "feat",
		sourceDriver: "git", containerDriver: "docker", notificationDriver: "tmux",
		creation: CellCreation{status: CreationReady}, version: 3,
	}
	if group != want {
		t.Fatalf("group = %#v, want %#v", group, want)
	}
}

func TestCellGroupFactoryRestoreは未知のdriver名を受け入れる(t *testing.T) {
	group, err := CellGroupFactory{}.Restore("group", "", "118", "sample", "feat", "svn", "podman", "mail", "ready", "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if group.SourceDriver() != "svn" || group.ContainerDriver() != "podman" || group.NotificationDriver() != "mail" {
		t.Fatalf("group = %#v", group)
	}
}

func TestCellGroupFactoryRestoreは作成失敗の段階とエラーを戻す(t *testing.T) {
	group, err := CellGroupFactory{}.Restore("group", "", "118", "sample", "feat", "git", "none", "none", "failed", "containers", "docker failed", 1)
	if err != nil {
		t.Fatal(err)
	}
	if group.Creation() != (CellCreation{status: CreationFailed, failedStage: CreationStageContainers, lastError: "docker failed"}) {
		t.Fatalf("creation = %#v", group.Creation())
	}
}

func TestCellGroupFactoryRestoreは不正な値を拒否する(t *testing.T) {
	cases := map[string][10]string{
		"missing id":                {"", "118", "sample", "feat", "git", "none", "none", "ready", "", ""},
		"missing issue":             {"group", "", "sample", "feat", "git", "none", "none", "ready", "", ""},
		"missing template":          {"group", "118", "sample", "", "git", "none", "none", "ready", "", ""},
		"empty source driver":       {"group", "118", "sample", "feat", "", "none", "none", "ready", "", ""},
		"empty container driver":    {"group", "118", "sample", "feat", "git", "", "none", "ready", "", ""},
		"empty notification driver": {"group", "118", "sample", "feat", "git", "none", "", "ready", "", ""},
		"creation status":           {"group", "118", "sample", "feat", "git", "none", "none", "done", "", ""},
		"empty creation status":     {"group", "118", "sample", "feat", "git", "none", "none", "", "", ""},
		"failed without stage":      {"group", "118", "sample", "feat", "git", "none", "none", "failed", "", "boom"},
		"failed with bad stage":     {"group", "118", "sample", "feat", "git", "none", "none", "failed", "deploy", "boom"},
		"ready with bad stage":      {"group", "118", "sample", "feat", "git", "none", "none", "ready", "deploy", ""},
	}
	for name, v := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := (CellGroupFactory{}).Restore(v[0], "", v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8], v[9], 1); err == nil {
				t.Fatal("invalid value accepted")
			}
		})
	}
}

func TestCellGroupFactoryRestoreは版0を拒否する(t *testing.T) {
	if _, err := (CellGroupFactory{}).Restore("group", "", "118", "sample", "feat", "git", "none", "none", "ready", "", "", 0); err == nil {
		t.Fatal("version 0 accepted")
	}
}
