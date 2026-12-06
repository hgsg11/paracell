package cell

import (
	"reflect"
	"testing"
)

func TestCommanderCellFactoryRestoreは保存値と版からCellを戻す(t *testing.T) {
	workspace := newTestWorkspace(t, newTestWindow(t, "agent", "codex implement"), newTestWindow(t, "shell", ""))

	commander, err := CommanderCellFactory{}.Restore("commander", "group", workspace, "pending", 7)

	if err != nil {
		t.Fatal(err)
	}
	want := CommanderCell{id: "commander", cellGroupID: "group", workspace: workspace, status: Pending, version: 7}
	if !reflect.DeepEqual(commander, want) {
		t.Fatalf("commander = %#v, want %#v", commander, want)
	}
}

func TestCommanderCellFactoryRestoreは未知のworkspace_driver名を受け入れる(t *testing.T) {
	workspace, err := NewWorkspace("screen", nil)
	if err != nil {
		t.Fatal(err)
	}

	commander, err := CommanderCellFactory{}.Restore("commander", "group", workspace, "ready", 1)

	if err != nil {
		t.Fatal(err)
	}
	if commander.Workspace().Driver() != "screen" {
		t.Fatalf("driver = %q", commander.Workspace().Driver())
	}
}

func TestCommanderCellFactoryRestoreは不正な値を拒否する(t *testing.T) {
	workspace := newTestWorkspace(t)
	cases := map[string]func() error{
		"status": func() error {
			_, err := CommanderCellFactory{}.Restore("commander", "group", workspace, "running", 1)
			return err
		},
		"version 0": func() error {
			_, err := CommanderCellFactory{}.Restore("commander", "group", workspace, "ready", 0)
			return err
		},
		"id": func() error {
			_, err := CommanderCellFactory{}.Restore("", "group", workspace, "ready", 1)
			return err
		},
		"CellGroup reference": func() error {
			_, err := CommanderCellFactory{}.Restore("commander", "", workspace, "ready", 1)
			return err
		},
	}
	for name, restore := range cases {
		t.Run(name, func(t *testing.T) {
			if err := restore(); err == nil {
				t.Fatal("invalid value accepted")
			}
		})
	}
}
