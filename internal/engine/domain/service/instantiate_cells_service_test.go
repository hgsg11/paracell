package service

import (
	"fmt"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain/template"
)

type sequentialIDs struct{ next int }

func (s *sequentialIDs) NewID() string {
	s.next++
	return fmt.Sprintf("id-%d", s.next)
}

func TestInstantiateCellsServiceはテンプレートからブランチ付きのTargetCellとDependencyCellとCommanderCellを作る(t *testing.T) {
	group := newResourceTestGroup(t)
	window, err := template.NewWindow("agent", "codex")
	if err != nil {
		t.Fatal(err)
	}
	commanderSpec, err := template.NewCommanderCellSpec("commander", template.NewWorkspaceTemplate([]template.Window{window}))
	if err != nil {
		t.Fatal(err)
	}
	dependencySpec, err := template.NewDependencyCellSpec("postgres")
	if err != nil {
		t.Fatal(err)
	}
	targetSpec := newResourceTestSpec(t, "api", template.Environment{Name: "ROLE", Value: "api"})

	commander, targets, dependencies, err := InstantiateCellsService(group, commanderSpec, []template.TargetCellSpec{targetSpec}, []template.DependencyCellSpec{dependencySpec}, template.Tmux, "feat/", "commander", &sequentialIDs{})

	if err != nil {
		t.Fatal(err)
	}
	if commander.ID() != "commander" || commander.CellGroupID() != "group" || commander.Workspace().Driver() != "tmux" || commander.Workspace().Windows()[0].Command() != "codex" {
		t.Fatalf("commander = %#v", commander)
	}
	source, ok := targets[0].Source()
	if !ok || source.Branch() != "feat/42" || source.Path() != "." || source.Base() != "main" {
		t.Fatalf("source = %#v", source)
	}
	if targets[0].Containers()[0].SourceContainer() != "app" || targets[0].CellGroupID() != "group" {
		t.Fatalf("target = %#v", targets[0])
	}
	if dependencies[0].Container().SourceContainer() != "postgres" || dependencies[0].ID() != "id-1" || targets[0].ID() != "id-2" {
		t.Fatalf("dependency = %#v, target = %#v", dependencies[0], targets[0])
	}
	for _, version := range []uint64{commander.Version(), targets[0].Version(), dependencies[0].Version()} {
		if version != 0 {
			t.Fatalf("new Cell version = %d", version)
		}
	}
}

func TestInstantiateCellsServiceはsourceのないTargetCellをコンテナだけで作る(t *testing.T) {
	group := newResourceTestGroup(t)
	commanderSpec, err := template.NewCommanderCellSpec("commander", template.NewWorkspaceTemplate(nil))
	if err != nil {
		t.Fatal(err)
	}
	containerTemplate, err := template.NewContainerTemplate("app", template.Target, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	targetSpec, err := template.NewTargetCellSpec("api", nil, []template.ContainerTemplate{containerTemplate})
	if err != nil {
		t.Fatal(err)
	}

	_, targets, _, err := InstantiateCellsService(group, commanderSpec, []template.TargetCellSpec{targetSpec}, nil, template.Tmux, "feat/", "commander", &sequentialIDs{})

	if err != nil {
		t.Fatal(err)
	}
	if _, ok := targets[0].Source(); ok {
		t.Fatalf("target source = %#v", targets[0])
	}
	containers := targets[0].Containers()
	if len(containers) != 1 || containers[0].SourceContainer() != "app" {
		t.Fatalf("containers = %#v", containers)
	}
}
