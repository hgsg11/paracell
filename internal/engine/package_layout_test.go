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
	internalImportPath = "github.com/hgsg11/paracell/internal/"
	appImportPath      = internalImportPath + "app"
	factoryImportPath  = internalImportPath + "factory"
	engineImportPath   = internalImportPath + "engine"
	temporalImportPath = "go.temporal.io"
)

func importsUnder(imported string, packagePath string) bool {
	return imported == packagePath || strings.HasPrefix(imported, packagePath+"/")
}

func goFileImports(t *testing.T, dir string) map[string][]string {
	t.Helper()
	imports := map[string][]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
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
		imports[path] = []string{}
		for _, spec := range parsed.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			imports[path] = append(imports[path], imported)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return imports
}

func TestEngine_AC3_engine以下のパッケージはinternal_appもinternal_factoryもimportしない(t *testing.T) {
	imports := goFileImports(t, ".")
	engineImports := 0
	for path, imported := range imports {
		for _, packagePath := range imported {
			if importsUnder(packagePath, engineImportPath) {
				engineImports++
			}
			for _, forbidden := range []string{appImportPath, factoryImportPath} {
				if importsUnder(packagePath, forbidden) {
					t.Errorf("%s imports %s; internal/engine must not depend on %s", path, packagePath, forbidden)
				}
			}
		}
	}
	if len(imports) == 0 {
		t.Fatal("no Go files were parsed under internal/engine")
	}
	if engineImports == 0 {
		t.Fatalf("no import of %s was seen in %d parsed files", engineImportPath, len(imports))
	}
}

func TestEngine_AC3_AC5_internal_factory以下のパッケージはinternal_engineもinternal_appもimportしない(t *testing.T) {
	imports := goFileImports(t, filepath.Join("..", "factory"))
	if len(imports) == 0 {
		t.Fatal("no Go files were parsed under internal/factory")
	}
	for path, imported := range imports {
		for _, packagePath := range imported {
			for _, forbidden := range []string{engineImportPath, appImportPath} {
				if importsUnder(packagePath, forbidden) {
					t.Errorf("%s imports %s; internal/factory must not depend on %s", path, packagePath, forbidden)
				}
			}
		}
	}
}

func TestFactory_AC5_factoryのdomainはTemporalもfactoryのほかのパッケージもimportしない(t *testing.T) {
	imports := goFileImports(t, filepath.Join("..", "factory", "domain"))
	if len(imports) == 0 {
		t.Fatal("no Go files were parsed under internal/factory/domain")
	}
	for path, imported := range imports {
		for _, packagePath := range imported {
			if importsUnder(packagePath, temporalImportPath) {
				t.Errorf("%s imports %s; the factory domain must not depend on Temporal", path, packagePath)
			}
			if importsUnder(packagePath, factoryImportPath) && !importsUnder(packagePath, factoryImportPath+"/domain") {
				t.Errorf("%s imports %s; the factory domain must not depend on the rest of internal/factory", path, packagePath)
			}
		}
	}
}

func TestFactory_AC5_internal_factoryはTemporalを使う(t *testing.T) {
	imports := goFileImports(t, filepath.Join("..", "factory"))
	for _, imported := range imports {
		for _, packagePath := range imported {
			if importsUnder(packagePath, temporalImportPath) {
				return
			}
		}
	}
	t.Fatalf("no file under internal/factory imports %s", temporalImportPath)
}

func TestEngine_AC3_importsUnderはパッケージとその配下だけを含める(t *testing.T) {
	cases := map[string]bool{
		appImportPath:                      true,
		appImportPath + "/cli":             true,
		appImportPath + "lication":         false,
		factoryImportPath + "/worker":      true,
		engineImportPath + "/usecase":      true,
		internalImportPath + "engineering": false,
		"github.com/other/internal/app":    false,
	}
	for imported, want := range cases {
		if got := importsUnder(imported, appImportPath) || importsUnder(imported, factoryImportPath) || importsUnder(imported, engineImportPath); got != want {
			t.Errorf("importsUnder(%q) = %v, want %v", imported, got, want)
		}
	}
}

func TestEngine_AC2_internal_engineにappパッケージが残っていない(t *testing.T) {
	if _, err := os.Stat("app"); !os.IsNotExist(err) {
		t.Errorf("app exists under internal/engine (stat error: %v)", err)
	}
}

func TestEngine_AC3_移動前のパッケージディレクトリがinternal直下に残っていない(t *testing.T) {
	for _, name := range []string{"domain", "usecase", "adapter", "query"} {
		if _, err := os.Stat(filepath.Join("..", name)); !os.IsNotExist(err) {
			t.Errorf("internal/%s exists outside internal/engine (stat error: %v)", name, err)
		}
	}
}
