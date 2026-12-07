package cell

import (
	"reflect"
	"testing"
)

func newTestContainer(t *testing.T, sourceContainer string) Container {
	t.Helper()
	container, err := NewContainer(nil, sourceContainer)
	if err != nil {
		t.Fatal(err)
	}
	return container
}

func TestNewTargetCellはsourceかcontainerを必須にし版0で作る(t *testing.T) {
	source, err := NewSource(".", "main", "feat/118")
	if err != nil {
		t.Fatal(err)
	}

	target, err := NewTargetCell("t1", "group", "api", &source, nil)

	if err != nil {
		t.Fatal(err)
	}
	if got, ok := target.Source(); !ok || got != source || target.Version() != 0 {
		t.Fatalf("target = %#v", target)
	}
	if _, err := NewTargetCell("t1", "group", "api", nil, nil); err == nil {
		t.Fatal("target without source or container accepted")
	}
	for _, input := range [][3]string{{"", "group", "api"}, {"t1", "", "api"}, {"t1", "group", ""}} {
		if _, err := NewTargetCell(input[0], input[1], input[2], &source, nil); err == nil {
			t.Fatalf("NewTargetCell(%v) returned no error", input)
		}
	}
}

func TestNewSourceはbranchだけを必須にする(t *testing.T) {
	if _, err := NewSource(".", "main", ""); err == nil {
		t.Fatal("empty branch accepted")
	}
	source, err := NewSource("../outside", "", "feat/1")
	if err != nil {
		t.Fatal(err)
	}
	if source.Path() != "../outside" || source.Branch() != "feat/1" {
		t.Fatalf("source = %#v", source)
	}
}

func TestNewContainerはsource_containerを必須にし渡されたnetworkを共有しない(t *testing.T) {
	network := []string{"bridge"}
	container, err := NewContainer(network, "app")
	if err != nil {
		t.Fatal(err)
	}

	network[0] = "changed"

	if !reflect.DeepEqual(container.Network(), []string{"bridge"}) {
		t.Fatalf("network = %v", container.Network())
	}
	if _, err := NewContainer(nil, ""); err == nil {
		t.Fatal("empty source container accepted")
	}
}

func TestTargetCellRecordNetworksは自分のコンテナのネットワークだけを記録する(t *testing.T) {
	target, err := NewTargetCell("t1", "group", "api", nil, []Container{newTestContainer(t, "app"), newTestContainer(t, "db")})
	if err != nil {
		t.Fatal(err)
	}
	before := target.Containers()

	target.RecordNetworks(map[string][]string{"app": {"bridge", "cell"}, "other": {"x"}})

	containers := target.Containers()
	if !reflect.DeepEqual(containers[0].Network(), []string{"bridge", "cell"}) || len(containers[1].Network()) != 0 {
		t.Fatalf("containers = %#v", containers)
	}
	if len(before[0].Network()) != 0 {
		t.Fatalf("an earlier copy changed: %#v", before)
	}
}

func TestTargetCellFactoryRestoreは版を戻し版0を拒否する(t *testing.T) {
	containers := []Container{newTestContainer(t, "app")}

	target, err := TargetCellFactory{}.Restore("t1", "group", "api", nil, containers, 4)

	if err != nil || target.Version() != 4 || target.Name() != "api" {
		t.Fatalf("target = %#v, err = %v", target, err)
	}
	if _, err := (TargetCellFactory{}).Restore("t1", "group", "api", nil, containers, 0); err == nil {
		t.Fatal("version 0 accepted")
	}
	if _, err := (TargetCellFactory{}).Restore("t1", "group", "api", nil, nil, 1); err == nil {
		t.Fatal("target without source or container accepted")
	}
}

func TestDependencyCellは版0で作りRecordNetworksで自分のコンテナのネットワークを記録する(t *testing.T) {
	dependency, err := NewDependencyCell("d1", "group", "db", newTestContainer(t, "db"))
	if err != nil {
		t.Fatal(err)
	}

	dependency.RecordNetworks([]string{"compose", "cell"})

	if dependency.Version() != 0 || !reflect.DeepEqual(dependency.Container().Network(), []string{"compose", "cell"}) {
		t.Fatalf("dependency = %#v", dependency)
	}
}

func TestNewDependencyCellはIDとCellGroupと名前とコンテナを必須にする(t *testing.T) {
	db := newTestContainer(t, "db")
	for name, input := range map[string]struct {
		id, cellGroupID, name string
		container             Container
	}{
		"empty id":        {"", "group", "db", db},
		"empty CellGroup": {"d1", "", "db", db},
		"empty name":      {"d1", "group", "", db},
		"empty container": {"d1", "group", "db", Container{}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewDependencyCell(input.id, input.cellGroupID, input.name, input.container)

			if err == nil {
				t.Fatal("invalid dependency accepted")
			}
		})
	}
}

func TestDependencyCellFactoryRestoreは版を戻し版0を拒否する(t *testing.T) {
	dependency, err := DependencyCellFactory{}.Restore("d1", "group", "db", newTestContainer(t, "db"), 2)

	if err != nil || dependency.Version() != 2 {
		t.Fatalf("dependency = %#v, err = %v", dependency, err)
	}
	if _, err := (DependencyCellFactory{}).Restore("d1", "group", "db", newTestContainer(t, "db"), 0); err == nil {
		t.Fatal("version 0 accepted")
	}
	if _, err := (DependencyCellFactory{}).Restore("d1", "group", "", newTestContainer(t, "db"), 1); err == nil {
		t.Fatal("dependency without name accepted")
	}
	if _, err := (DependencyCellFactory{}).Restore("d1", "group", "db", Container{}, 1); err == nil {
		t.Fatal("dependency without container accepted")
	}
}

func TestContainerResourcesは共有コンテナをDependencyCellのものとして持ちTargetごとのネットワークを返す(t *testing.T) {
	app := NewTargetContainerResource("cell-api-app", "api", "app", ".", newTestContainer(t, "app"), []Environment{NewEnvironment("A", "B")}, []Mount{NewMount("/data", "data")})
	db := NewDependencyContainerResource(newTestContainer(t, "db"))
	resources := NewContainerResources("42", "sample", "cell-42", "", []ContainerResource{app, db})

	networks := resources.NetworksOfTarget("api", map[string][]string{"cell-api-app": {"cell-42"}, "db": {"compose"}})

	if app.IsShared() || !db.IsShared() || db.Name() != "db" {
		t.Fatalf("app shared = %t, db = %#v", app.IsShared(), db)
	}
	if !reflect.DeepEqual(networks, map[string][]string{"app": {"cell-42"}}) {
		t.Fatalf("networks = %v", networks)
	}
	if !resources.HasContainers() || NewContainerResources("42", "sample", "cell-42", "", nil).HasContainers() {
		t.Fatal("HasContainers does not follow the items")
	}
	if app.Environments()[0].Value() != "B" || app.Mounts()[0].SourcePath() != "data" {
		t.Fatalf("app = %#v", app)
	}
}

func TestContainerとContainerResourceとContainerResourcesのslice_getterは書き換えても持ち主を変えない(t *testing.T) {
	container, err := NewContainer([]string{"bridge"}, "app")
	if err != nil {
		t.Fatal(err)
	}
	resource := NewTargetContainerResource("cell-api-app", "api", "app", ".", container, []Environment{NewEnvironment("A", "B")}, []Mount{NewMount("/data", "data")})
	resources := NewContainerResources("42", "sample", "cell-42", "", []ContainerResource{resource})

	container.Network()[0] = "changed"
	resource.Network()[0] = "changed"
	resource.Environments()[0] = NewEnvironment("X", "Y")
	resource.Mounts()[0] = NewMount("/x", "y")
	resources.Items()[0] = NewDependencyContainerResource(container)

	if container.Network()[0] != "bridge" || resource.Network()[0] != "bridge" {
		t.Fatalf("container network = %v, resource network = %v", container.Network(), resource.Network())
	}
	if resource.Environments()[0] != NewEnvironment("A", "B") || resource.Mounts()[0] != NewMount("/data", "data") {
		t.Fatalf("environments = %#v, mounts = %#v", resource.Environments(), resource.Mounts())
	}
	if resources.Items()[0].Name() != "cell-api-app" {
		t.Fatalf("items = %#v", resources.Items())
	}
}
