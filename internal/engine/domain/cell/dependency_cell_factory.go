package cell

type DependencyCellFactory struct{}

func (DependencyCellFactory) Restore(id, cellGroupID, name string, container Container, version uint64) (DependencyCell, error) {
	if err := requireRestoredVersion("DependencyCell", id, version); err != nil {
		return DependencyCell{}, err
	}
	dependency, err := NewDependencyCell(id, cellGroupID, name, container)
	if err != nil {
		return DependencyCell{}, err
	}
	dependency.version = version
	return dependency, nil
}
