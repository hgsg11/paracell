package factory_test

import (
	"bufio"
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
	paracellModulePath = "github.com/hgsg11/paracell"
	factoryModulePath  = paracellModulePath + "/factory"
	temporalImportPath = "go.temporal.io"
	moduleRoot         = ".."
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

func requiredModules(t *testing.T, goMod string) []string {
	t.Helper()
	file, err := os.Open(goMod)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var modules []string
	inBlock := false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		switch {
		case len(fields) == 0:
		case inBlock && fields[0] == ")":
			inBlock = false
		case inBlock:
			modules = append(modules, fields[0])
		case (fields[0] == "require" || fields[0] == "replace") && len(fields) > 1 && fields[1] == "(":
			inBlock = true
		case (fields[0] == "require" || fields[0] == "replace") && len(fields) > 1:
			modules = append(modules, fields[1])
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return modules
}

func TestModule_AC3_ファクトリーのgo_modはパラセルのモジュールをrequireしない(t *testing.T) {
	modules := requiredModules(t, filepath.Join(moduleRoot, "go.mod"))

	if len(modules) == 0 {
		t.Fatal("no module was read from factory/go.mod")
	}
	for _, module := range modules {
		if importsUnder(module, paracellModulePath) {
			t.Errorf("factory/go.mod requires or replaces %s", module)
		}
	}
}

func TestModule_AC3_requiredModulesはrequireとreplaceの1行と塊を読む(t *testing.T) {
	goMod := filepath.Join(t.TempDir(), "go.mod")
	content := "module example.com/m\n\ngo 1.26.0\n\nrequire example.com/single v1.0.0\n\nrequire (\n\texample.com/a v1.0.0\n\texample.com/b v1.0.0 // indirect\n)\n\nreplace example.com/c => ../c\n"
	if err := os.WriteFile(goMod, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	modules := requiredModules(t, goMod)

	if want := "example.com/single example.com/a example.com/b example.com/c"; strings.Join(modules, " ") != want {
		t.Fatalf("modules = %v, want %s", modules, want)
	}
}

func TestModule_AC3_ファクトリーのGoファイルはパラセルのパッケージをimportしない(t *testing.T) {
	imports := goFileImports(t, moduleRoot)
	if len(imports) == 0 {
		t.Fatal("no Go files were parsed in the factory module")
	}
	for path, imported := range imports {
		for _, packagePath := range imported {
			if importsUnder(packagePath, paracellModulePath) && !importsUnder(packagePath, factoryModulePath) {
				t.Errorf("%s imports %s; the factory calls paracell only through its command", path, packagePath)
			}
		}
	}
}

func TestFactory_AC2_factoryのdomainの下はportパッケージだけ(t *testing.T) {
	entries, err := os.ReadDir("domain")
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	if len(names) != 1 || names[0] != "port" {
		t.Fatalf("factory/internal/domain holds %v, want only port", names)
	}
}

func TestFactory_AC2_factoryのdomainは標準ライブラリだけをimportする(t *testing.T) {
	imports := goFileImports(t, "domain")
	if len(imports) == 0 {
		t.Fatal("no Go files were parsed under factory/internal/domain")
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
	err := filepath.WalkDir(moduleRoot, func(path string, entry fs.DirEntry, err error) error {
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
		t.Fatal("no Go files were parsed in the factory module")
	}
	for _, removed := range []string{filepath.Join("domain", "ticket"), "port"} {
		if _, err := os.Stat(removed); !os.IsNotExist(err) {
			t.Errorf("factory/internal/%s exists (stat error: %v)", removed, err)
		}
	}
}

func TestFactory_AC5_factoryはTemporalを使う(t *testing.T) {
	imports := goFileImports(t, moduleRoot)
	for _, imported := range imports {
		for _, packagePath := range imported {
			if importsUnder(packagePath, temporalImportPath) {
				return
			}
		}
	}
	t.Fatalf("no file in the factory module imports %s", temporalImportPath)
}
