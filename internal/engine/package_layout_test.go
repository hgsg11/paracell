package engine_test

import (
	"go/ast"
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

func TestFactory_AC2_factoryのdomainの下はportパッケージだけ(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join("..", "factory", "domain"))
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	if len(names) != 1 || names[0] != "port" {
		t.Fatalf("internal/factory/domain holds %v, want only port", names)
	}
}

func TestFactory_AC2_factoryのdomainは標準ライブラリだけをimportする(t *testing.T) {
	imports := goFileImports(t, filepath.Join("..", "factory", "domain"))
	if len(imports) == 0 {
		t.Fatal("no Go files were parsed under internal/factory/domain")
	}
	for path, imported := range imports {
		for _, packagePath := range imported {
			if first, _, _ := strings.Cut(packagePath, "/"); strings.Contains(first, ".") {
				t.Errorf("%s imports %s; the factory domain must import only the standard library", path, packagePath)
			}
		}
	}
}

func TestFactory_AC3_状態を持つ型とSearch_Attributeとqueryがfactoryのコードにない(t *testing.T) {
	removedTypes := map[string]bool{"Ticket": true, "TicketStatus": true, "BoardColumns": true, "Issues": true, "ImplementingSlots": true}
	removedCalls := map[string]bool{"UpsertTypedSearchAttributes": true, "SetQueryHandler": true}
	parsed := 0
	err := filepath.WalkDir(filepath.Join("..", "factory"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		parsed++
		ast.Inspect(file, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.TypeSpec:
				if removedTypes[n.Name.Name] {
					t.Errorf("%s declares type %s", path, n.Name.Name)
				}
			case *ast.Ident:
				if removedCalls[n.Name] {
					t.Errorf("%s uses %s", path, n.Name)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if parsed == 0 {
		t.Fatal("no Go files were parsed under internal/factory")
	}
	for _, removed := range []string{filepath.Join("domain", "ticket"), "port"} {
		if _, err := os.Stat(filepath.Join("..", "factory", removed)); !os.IsNotExist(err) {
			t.Errorf("internal/factory/%s exists (stat error: %v)", removed, err)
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
