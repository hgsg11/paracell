package cell

import "fmt"

type Container struct {
	network         []string
	sourceContainer string
}

func NewContainer(network []string, sourceContainer string) (Container, error) {
	if sourceContainer == "" {
		return Container{}, fmt.Errorf("source container is required")
	}
	return Container{network: append([]string(nil), network...), sourceContainer: sourceContainer}, nil
}

func (c Container) Network() []string { return append([]string(nil), c.network...) }

func (c Container) SourceContainer() string { return c.sourceContainer }

func (c Container) connectedTo(network []string) Container {
	return Container{network: append([]string(nil), network...), sourceContainer: c.sourceContainer}
}
