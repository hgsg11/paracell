package service

import (
	"reflect"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/template"
)

func newResourceTestGroup(t *testing.T) cell.CellGroup {
	t.Helper()
	group, err := cell.NewCellGroup("group", "42", "My App", "feat", "git", "docker", "none", "")
	if err != nil {
		t.Fatal(err)
	}
	return group
}

func newResourceTestTarget(t *testing.T, name string, sourcePath string, containers ...string) cell.TargetCell {
	t.Helper()
	var source *cell.Source
	if sourcePath != "" {
		value, err := cell.NewSource(sourcePath, "main", "feat/42")
		if err != nil {
			t.Fatal(err)
		}
		source = &value
	}
	items := make([]cell.Container, 0, len(containers))
	for _, containerName := range containers {
		container, err := cell.NewContainer(nil, containerName)
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, container)
	}
	target, err := cell.NewTargetCell("id-"+name, "group", name, source, items)
	if err != nil {
		t.Fatal(err)
	}
	return target
}

func newResourceTestSpec(t *testing.T, target string, environment template.Environment, mounts ...template.Mount) template.TargetCellSpec {
	t.Helper()
	container, err := template.NewContainerTemplate("app", template.Target, []template.Environment{environment}, mounts)
	if err != nil {
		t.Fatal(err)
	}
	source, err := template.NewSourceTemplate(".", "main")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := template.NewTargetCellSpec(target, &source, []template.ContainerTemplate{container})
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func TestBuildContainerResourcesServiceはターゲットごとのテンプレートの環境変数とマウントをcellの値に詰め替える(t *testing.T) {
	mount, err := template.NewMount("/data", "fixtures")
	if err != nil {
		t.Fatal(err)
	}
	specs := []template.TargetCellSpec{
		newResourceTestSpec(t, "api", template.Environment{Name: "ROLE", Value: "api"}, mount),
		newResourceTestSpec(t, "worker", template.Environment{Name: "ROLE", Value: "worker"}),
	}
	targets := []cell.TargetCell{newResourceTestTarget(t, "api", ".", "app"), newResourceTestTarget(t, "worker", ".", "app")}

	resources := BuildContainerResourcesService(newResourceTestGroup(t), targets, nil, specs)

	if resources.CellDirectory() != ".paracell/cells/42" || len(resources.Items()) != 2 {
		t.Fatalf("resources = %#v", resources)
	}
	for _, item := range resources.Items() {
		if len(item.Environments()) != 1 || item.Environments()[0].Name() != "ROLE" || item.Environments()[0].Value() != item.Target() {
			t.Fatalf("target %q got environments %#v", item.Target(), item.Environments())
		}
		if item.SourcePath() != ".paracell/cells/42" || item.Role() != "app."+item.Target() || item.IsShared() {
			t.Fatalf("target %q item = %#v", item.Target(), item)
		}
	}
	if want := []cell.Mount{cell.NewMount("/data", "fixtures")}; !reflect.DeepEqual(resources.Items()[0].Mounts(), want) {
		t.Fatalf("mounts = %#v", resources.Items()[0].Mounts())
	}
}

func TestBuildContainerResourcesServiceはSourcePathのWorktreeとCellDirectoryを渡す(t *testing.T) {
	group := newResourceTestGroup(t)

	resources := BuildContainerResourcesService(group, []cell.TargetCell{newResourceTestTarget(t, "frontend", "frontend", "web")}, nil, nil)
	without := BuildContainerResourcesService(group, []cell.TargetCell{newResourceTestTarget(t, "db", "", "db")}, nil, nil)

	item := resources.Items()[0]
	if resources.CellDirectory() != ".paracell/cells/42" || item.SourcePath() != ".paracell/cells/42/frontend" {
		t.Fatalf("cell directory = %q, source path = %q", resources.CellDirectory(), item.SourcePath())
	}
	if item.Name() != "paracell-My-App-42-frontend-web" || resources.Network() != "paracell-My-App-42" {
		t.Fatalf("container name = %q, network = %q", item.Name(), resources.Network())
	}
	if without.CellDirectory() != "" {
		t.Fatalf("cell directory without sources = %q", without.CellDirectory())
	}
}

func TestBuildContainerResourcesServiceはDependencyCellのコンテナを共有コンテナにする(t *testing.T) {
	container, err := cell.NewContainer(nil, "postgres")
	if err != nil {
		t.Fatal(err)
	}
	dependency, err := cell.NewDependencyCell("d1", "group", "postgres", container)
	if err != nil {
		t.Fatal(err)
	}

	resources := BuildContainerResourcesService(newResourceTestGroup(t), nil, []cell.DependencyCell{dependency}, nil)

	item := resources.Items()[0]
	if !item.IsShared() || item.Name() != "postgres" || item.SourceContainer() != "postgres" {
		t.Fatalf("item = %#v", item)
	}
}
