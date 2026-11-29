package cell

import (
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/template"
)

type Source struct {
	Path   string
	Base   string
	Branch string
}

func NewSource(path string, base string, branch string) (Source, error) {
	sourceTemplate, err := template.NewSourceTemplate(path, base)
	if err != nil {
		return Source{}, err
	}
	if branch == "" {
		return Source{}, fmt.Errorf("source branch is required")
	}
	return Source{Path: sourceTemplate.Path, Base: base, Branch: branch}, nil
}
