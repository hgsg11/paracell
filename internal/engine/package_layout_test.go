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
	engineImportPath   = internalImportPath + "engine"
	temporalImportPath = "go.temporal.io"
	moduleRoot         = "../.."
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

func TestEngine_AC3_engine以下のパッケージはinternal_appをimportしない(t *testing.T) {
	imports := goFileImports(t, ".")
	engineImports := 0
	for path, imported := range imports {
		for _, packagePath := range imported {
			if importsUnder(packagePath, engineImportPath) {
				engineImports++
			}
			if importsUnder(packagePath, appImportPath) {
				t.Errorf("%s imports %s; internal/engine must not depend on %s", path, packagePath, appImportPath)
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

func TestModule_AC2_パラセルのgo_modはTemporalをrequireしない(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(moduleRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(content), temporalImportPath) {
		t.Fatalf("go.mod of the paracell module requires %s", temporalImportPath)
	}
}

func TestModule_AC2_パラセルのモジュールのGoファイルにファクトリーのパッケージと橋渡しが出てこない(t *testing.T) {
	removed := []string{"internal/" + "factory", "Engine" + "Bridge"}
	parsed := 0
	err := filepath.WalkDir(moduleRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != moduleRoot && (strings.HasPrefix(entry.Name(), ".") || fileExists(filepath.Join(path, "go.mod"))) {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		parsed++
		for _, name := range removed {
			if strings.Contains(string(content), name) {
				t.Errorf("%s mentions %s", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if parsed == 0 {
		t.Fatal("no Go files were read in the paracell module")
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestEngine_AC3_importsUnderはパッケージとその配下だけを含める(t *testing.T) {
	cases := map[string]bool{
		appImportPath:                      true,
		appImportPath + "/cli":             true,
		appImportPath + "lication":         false,
		engineImportPath + "/usecase":      true,
		internalImportPath + "engineering": false,
		"github.com/other/internal/app":    false,
	}
	for imported, want := range cases {
		if got := importsUnder(imported, appImportPath) || importsUnder(imported, engineImportPath); got != want {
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
