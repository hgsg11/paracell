package container

import (
	"context"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

type NoopAdapter struct{}

func NewNoopAdapter() NoopAdapter { return NoopAdapter{} }

func (a NoopAdapter) CreateContainers(ctx context.Context, resources cell.ContainerResources) (map[string][]string, error) {
	_ = ctx
	_ = resources
	return map[string][]string{}, nil
}

func (a NoopAdapter) CleanContainers(ctx context.Context, resources cell.ContainerResources) error {
	_ = ctx
	_ = resources
	return nil
}
