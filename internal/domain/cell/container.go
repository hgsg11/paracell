package cell

import (
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/template"
)

type Container struct {
	Network         []string
	SourceContainer string
	Mode            template.Mode
}

func NewContainer(network []string, sourceContainer string, mode template.Mode) (Container, error) {
	if sourceContainer == "" {
		return Container{}, fmt.Errorf("source container is required")
	}
	validatedMode, err := template.NewMode(string(mode))
	if err != nil {
		return Container{}, err
	}
	return Container{Network: append([]string(nil), network...), SourceContainer: sourceContainer, Mode: validatedMode}, nil
}
