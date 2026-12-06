package cell

type ContainerResource struct {
	name            string
	target          string
	role            string
	sourcePath      string
	network         []string
	sourceContainer string
	shared          bool
	environments    []Environment
	mounts          []Mount
}

func NewTargetContainerResource(name, target, role, sourcePath string, container Container, environments []Environment, mounts []Mount) ContainerResource {
	return ContainerResource{
		name: name, target: target, role: role, sourcePath: sourcePath,
		network: container.Network(), sourceContainer: container.sourceContainer,
		environments: append([]Environment(nil), environments...), mounts: append([]Mount(nil), mounts...),
	}
}

func NewDependencyContainerResource(container Container) ContainerResource {
	return ContainerResource{
		name: container.sourceContainer, network: container.Network(), sourceContainer: container.sourceContainer, shared: true,
	}
}

func (r ContainerResource) Name() string { return r.name }

func (r ContainerResource) Target() string { return r.target }

func (r ContainerResource) Role() string { return r.role }

func (r ContainerResource) SourcePath() string { return r.sourcePath }

func (r ContainerResource) Network() []string { return append([]string(nil), r.network...) }

func (r ContainerResource) SourceContainer() string { return r.sourceContainer }

func (r ContainerResource) IsShared() bool { return r.shared }

func (r ContainerResource) Environments() []Environment {
	return append([]Environment(nil), r.environments...)
}

func (r ContainerResource) Mounts() []Mount { return append([]Mount(nil), r.mounts...) }
