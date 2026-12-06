package cell

import "fmt"

type DependencyCell struct {
	id          string
	cellGroupID string
	name        string
	container   Container
	version     uint64
}

func NewDependencyCell(id, cellGroupID, name string, container Container) (DependencyCell, error) {
	if id == "" || cellGroupID == "" || name == "" {
		return DependencyCell{}, fmt.Errorf("dependency cell id, CellGroup reference, and name are required")
	}
	if container.sourceContainer == "" {
		return DependencyCell{}, fmt.Errorf("dependency cell %q requires one dependency container", name)
	}
	return DependencyCell{id: id, cellGroupID: cellGroupID, name: name, container: container}, nil
}

func (d DependencyCell) ID() string { return d.id }

func (d DependencyCell) CellGroupID() string { return d.cellGroupID }

func (d DependencyCell) Name() string { return d.name }

func (d DependencyCell) Container() Container { return d.container }

func (d DependencyCell) Version() uint64 { return d.version }

func (d *DependencyCell) RecordNetworks(network []string) {
	d.container = d.container.connectedTo(network)
}
