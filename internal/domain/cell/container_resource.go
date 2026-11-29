package cell

import "github.com/hgsg11/paracell/internal/domain/template"

type ContainerResource struct {
	Name            string
	Target          string
	Role            string
	SourcePath      string
	Network         []string
	SourceContainer string
	Mode            template.Mode
	Environments    []template.Environment
	Mounts          []template.Mount
}

func NewContainerResource(name string, network []string, sourceContainer string, mode template.Mode, environments []template.Environment, mounts []template.Mount) ContainerResource {
	return ContainerResource{
		Name: name, Network: append([]string(nil), network...), SourceContainer: sourceContainer,
		Mode: mode, Environments: append([]template.Environment(nil), environments...), Mounts: append([]template.Mount(nil), mounts...),
	}
}
