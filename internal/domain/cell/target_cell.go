package cell

import "fmt"

type TargetCell struct {
	id          string
	cellGroupID string
	name        string
	source      *Source
	containers  []Container
	version     uint64
}

func NewTargetCell(id, cellGroupID, name string, source *Source, containers []Container) (TargetCell, error) {
	if id == "" || cellGroupID == "" || name == "" {
		return TargetCell{}, fmt.Errorf("target cell id, CellGroup reference, and name are required")
	}
	if source == nil && len(containers) == 0 {
		return TargetCell{}, fmt.Errorf("target cell %q requires a source or container", name)
	}
	for _, container := range containers {
		if container.sourceContainer == "" {
			return TargetCell{}, fmt.Errorf("target cell %q has a container without a source container", name)
		}
	}
	var sourceCopy *Source
	if source != nil {
		copied := *source
		sourceCopy = &copied
	}
	return TargetCell{id: id, cellGroupID: cellGroupID, name: name, source: sourceCopy, containers: append([]Container(nil), containers...)}, nil
}

func (t TargetCell) ID() string { return t.id }

func (t TargetCell) CellGroupID() string { return t.cellGroupID }

func (t TargetCell) Name() string { return t.name }

func (t TargetCell) Source() (Source, bool) {
	if t.source == nil {
		return Source{}, false
	}
	return *t.source, true
}

func (t TargetCell) Containers() []Container { return append([]Container(nil), t.containers...) }

func (t TargetCell) Version() uint64 { return t.version }

func (t *TargetCell) RecordNetworks(networks map[string][]string) {
	connected := make([]Container, len(t.containers))
	for i, container := range t.containers {
		connected[i] = container.connectedTo(networks[container.sourceContainer])
	}
	t.containers = connected
}
