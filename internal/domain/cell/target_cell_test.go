package cell

import (
	"testing"

	"github.com/hgsg11/paracell/internal/domain/template"
)

func TestRuntimeTargetHasNoDependencyReferences(t *testing.T) {
	source, _ := NewSource(".", "main", "feat/api")
	if _, err := NewTargetCell("target-id", "group-id", "api", &source, nil); err != nil {
		t.Fatal(err)
	}
	container, _ := NewContainer(nil, "web", template.Target)
	if _, err := NewTargetCell("target-id", "group-id", "api", nil, []*Container{&container}); err != nil {
		t.Fatal(err)
	}
}
