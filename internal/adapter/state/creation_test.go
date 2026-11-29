package state

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/template"
	"github.com/hgsg11/paracell/internal/usecase"
)

// creationPorts substitutes external resources while retaining real SQLite persistence.
type creationPorts struct {
	usecase.WorkspacePort
	config      template.Templates
	failedStage cell.CreationStage
	calls       []string
	nextID      int
}

func newCreationPorts(t *testing.T, failedStage cell.CreationStage) *creationPorts {
	t.Helper()
	source, _ := template.NewSourceTemplate(".", "main")
	repository, _ := template.NewTargetCellSpec("repository", &source, nil)
	web, _ := template.NewContainerTemplate("web", template.Target, nil, nil)
	target, _ := template.NewTargetCellSpec("web", nil, []template.ContainerTemplate{web})
	dependency, _ := template.NewDependencyCellSpec("database")
	commander, _ := template.NewCommanderCellSpec("workspace", template.NewWorkspaceTemplate(nil))
	tmpl, _ := template.NewUnresolvedTemplate("verify", &commander, []template.TargetCellSpec{repository, target}, []template.DependencyCellSpec{dependency})
	config, err := template.NewTemplates("verify", []template.Template{tmpl}, template.Tmux, template.Docker, template.Git, template.NoNotification, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &creationPorts{config: config, failedStage: failedStage}
}

func (p *creationPorts) NewID() string { p.nextID++; return fmt.Sprintf("cell-%d", p.nextID) }

func (p *creationPorts) Load(context.Context) (template.Templates, error)             { return p.config, nil }
func (p *creationPorts) Source(template.SourceDriverType) (usecase.SourcePort, error) { return p, nil }
func (p *creationPorts) Container(template.ContainerDriverType) (usecase.ContainerPort, error) {
	return p, nil
}
func (p *creationPorts) Workspace(template.WorkspaceDriverType) (usecase.WorkspacePort, error) {
	return p, nil
}
func (p *creationPorts) CreateSource(context.Context, cell.SourceResource) error {
	p.calls = append(p.calls, "source")
	if p.failedStage == cell.CreationStageSource {
		return errors.New("source failed")
	}
	return nil
}
func (p *creationPorts) CleanSource(context.Context, cell.SourceResource) error {
	p.calls = append(p.calls, "clean source")
	return nil
}
func (p *creationPorts) CopyWorkspaceFiles(context.Context, string, []string) error {
	p.calls = append(p.calls, "copy")
	return nil
}
func (p *creationPorts) RemoveCellDirectory(context.Context, string) error {
	p.calls = append(p.calls, "remove cell directory")
	return nil
}
func (p *creationPorts) CreateContainers(_ context.Context, resources cell.ContainerResources) (map[string][]string, error) {
	p.calls = append(p.calls, "containers")
	if p.failedStage == cell.CreationStageContainers {
		return nil, errors.New("containers failed")
	}
	networks := make(map[string][]string, len(resources.Items))
	for _, item := range resources.Items {
		networks[item.Name] = []string{"cell-network"}
	}
	return networks, nil
}
func (p *creationPorts) CleanContainers(context.Context, cell.ContainerResources) error {
	p.calls = append(p.calls, "clean containers")
	return nil
}
func (p *creationPorts) CreateWorkspace(context.Context, cell.WorkspaceResource) error {
	p.calls = append(p.calls, "workspace")
	if p.failedStage == cell.CreationStageWorkspace {
		return errors.New("workspace failed")
	}
	return nil
}
func (p *creationPorts) CleanWorkspace(context.Context, cell.WorkspaceResource) error {
	p.calls = append(p.calls, "clean workspace")
	return nil
}

func TestCellCreationPersistsAllStages(t *testing.T) {
	for _, failedStage := range []cell.CreationStage{"", cell.CreationStageSource, cell.CreationStageContainers, cell.CreationStageWorkspace} {
		t.Run(string(failedStage), func(t *testing.T) {
			ctx := context.Background()
			adapter := NewSQLiteCellAdapter(filepath.Join(t.TempDir(), "state.db"))
			ports := newCreationPorts(t, failedStage)
			fork := usecase.ForkCellUseCase{Config: ports, Cells: adapter, SourceFactory: ports, CellDirectory: ports, ContainerFactory: ports, WorkspaceFactory: ports, IDs: ports}
			commander, err := fork.Execute(ctx, usecase.ForkCellInput{Issue: "120", Template: "verify"})
			if failedStage == "" && err != nil {
				t.Fatal(err)
			}
			if failedStage != "" && (err == nil || err.Error() != string(failedStage)+" failed") {
				t.Fatalf("error = %v", err)
			}
			stored, err := adapter.LoadCells(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(stored.Groups) != 1 || len(stored.Commanders) != 1 || len(stored.Targets) != 2 || len(stored.Dependencies) != 1 {
				t.Fatalf("incomplete CellGroup: %#v", stored)
			}
			saved, group := stored.Commanders[0], stored.Groups[0]
			if saved.CellGroupID != group.ID || group.Issue != "120" {
				t.Fatalf("CommanderCell %#v does not refer to CellGroup %#v", saved, group)
			}
			if failedStage == "" {
				if group.Creation != (cell.CellCreation{Status: cell.CreationReady}) || !reflect.DeepEqual(commander, saved) {
					t.Fatalf("returned/persisted commander mismatch: %#v / %#v (%#v)", commander, saved, group)
				}
				if !reflect.DeepEqual(ports.calls, []string{"source", "containers", "workspace"}) {
					t.Fatalf("stages = %v", ports.calls)
				}
				if !reflect.DeepEqual(stored.Targets[1].Containers[0].Network, []string{"cell-network"}) || !reflect.DeepEqual(stored.Dependencies[0].Container.Network, []string{"cell-network"}) {
					t.Fatal("container networks not persisted")
				}
			} else {
				want := cell.CellCreation{Status: cell.CreationFailed, FailedStage: failedStage, LastError: string(failedStage) + " failed"}
				if group.Creation != want {
					t.Fatalf("failure not persisted: %#v", group)
				}
				if failedStage == cell.CreationStageWorkspace && !reflect.DeepEqual(ports.calls, []string{"source", "containers", "workspace", "clean containers"}) {
					t.Fatalf("rollback calls = %v", ports.calls)
				}
			}
			// Both completed and failed groups remain cleanable through the normal use case.
			if err := adapter.UpdateCells(ctx, func(set usecase.CellSet) (usecase.CellSet, error) { return set, set.Commanders[0].MarkMerged() }); err != nil {
				t.Fatal(err)
			}
			clean := usecase.CleanCellUseCase{Cells: adapter, SourceFactory: ports, CellDirectory: ports, ContainerFactory: ports, WorkspaceFactory: ports}
			if err := clean.Execute(ctx, usecase.CleanCellInput{Cell: "120"}); err != nil {
				t.Fatal(err)
			}
			stored, err = adapter.LoadCells(ctx)
			if err != nil || len(stored.Commanders)+len(stored.Targets)+len(stored.Dependencies) != 0 {
				t.Fatalf("cleanup: %#v, %v", stored, err)
			}
		})
	}
}
