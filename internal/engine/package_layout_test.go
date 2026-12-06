package engine_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	factoryImportPath = "github.com/hgsg11/paracell/internal/factory"
	engineImportPath  = "github.com/hgsg11/paracell/internal/engine/"
)

func TestEngine_AC5_engine以下のパッケージはinternal_factoryをimportしない(t *testing.T) {
	parsedFiles := 0
	engineImports := 0
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		parsedFiles++
		for _, spec := range parsed.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if strings.HasPrefix(imported, engineImportPath) {
				engineImports++
			}
			if imported == factoryImportPath || strings.HasPrefix(imported, factoryImportPath+"/") {
				t.Errorf("%s imports %s; the dependency runs only from internal/factory to internal/engine", path, imported)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if parsedFiles == 0 {
		t.Fatal("no Go files were parsed under internal/engine")
	}
	if engineImports == 0 {
		t.Fatalf("no import of %s* was seen in %d parsed files", engineImportPath, parsedFiles)
	}
}

func TestEngine_AC3_移動前のパッケージディレクトリがinternal直下に残っていない(t *testing.T) {
	for _, name := range []string{"domain", "usecase", "adapter", "app", "query"} {
		if _, err := os.Stat(filepath.Join("..", name)); !os.IsNotExist(err) {
			t.Errorf("internal/%s exists outside internal/engine (stat error: %v)", name, err)
		}
	}
}
