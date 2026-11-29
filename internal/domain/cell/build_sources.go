package cell

import "github.com/hgsg11/paracell/internal/domain/template"

func BuildSource(sourceTemplate template.SourceTemplate, issue string, branchPrefix string) (Source, error) {
	return NewSource(sourceTemplate.Path, sourceTemplate.Base, branchPrefix+issue)
}
