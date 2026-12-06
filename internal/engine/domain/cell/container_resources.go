package cell

type ContainerResources struct {
	cellName      string
	project       string
	network       string
	cellDirectory string
	items         []ContainerResource
}

func NewContainerResources(cellName string, project string, network string, cellDirectory string, items []ContainerResource) ContainerResources {
	return ContainerResources{cellName: cellName, project: project, network: network, cellDirectory: cellDirectory, items: append([]ContainerResource(nil), items...)}
}

func (r ContainerResources) CellName() string { return r.cellName }

func (r ContainerResources) Project() string { return r.project }

func (r ContainerResources) Network() string { return r.network }

func (r ContainerResources) CellDirectory() string { return r.cellDirectory }

func (r ContainerResources) Items() []ContainerResource {
	return append([]ContainerResource(nil), r.items...)
}

func (r ContainerResources) HasContainers() bool { return len(r.items) > 0 }

func (r ContainerResources) NetworksOfTarget(target string, networks map[string][]string) map[string][]string {
	byContainer := make(map[string][]string)
	for _, item := range r.items {
		if !item.shared && item.target == target {
			byContainer[item.sourceContainer] = append([]string(nil), networks[item.name]...)
		}
	}
	return byContainer
}
