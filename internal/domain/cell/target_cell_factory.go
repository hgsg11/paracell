package cell

type TargetCellFactory struct{}

func (TargetCellFactory) Restore(id, cellGroupID, name string, source *Source, containers []Container, version uint64) (TargetCell, error) {
	if err := requireRestoredVersion("TargetCell", id, version); err != nil {
		return TargetCell{}, err
	}
	target, err := NewTargetCell(id, cellGroupID, name, source, containers)
	if err != nil {
		return TargetCell{}, err
	}
	target.version = version
	return target, nil
}
