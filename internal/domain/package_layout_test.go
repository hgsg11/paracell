package domain_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const domainImportPath = "github.com/hgsg11/paracell/internal/domain"

var allowedDomainImports = map[string][]string{
	"template": nil,
	"cell":     nil,
	"agent":    nil,
	"review":   nil,
	"queue":    nil,
	"plan":     nil,
	"ticket":   nil,
	"service":  {"template", "cell", "agent", "review", "queue", "plan", "ticket"},
}

func TestDomain直下には共通エラーだけが残る(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if !strings.HasSuffix(file, "_test.go") && file != "errors.go" {
			t.Errorf("%s is in internal/domain; move it to a subpackage", file)
		}
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), "errors.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, decl := range parsed.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			names = append(names, decl.Name.Name)
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.ValueSpec:
					for _, name := range spec.Names {
						names = append(names, name.Name)
					}
				case *ast.TypeSpec:
					names = append(names, spec.Name.Name)
				}
			}
		}
	}
	if want := []string{"ErrNotFound", "ErrVersionConflict"}; strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("errors.go declares %v, want only %v", names, want)
	}
}

func TestServiceの各ファイルは2つ以上のドメインサブパッケージをまたぐ(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("service", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		subpackages := map[string]bool{}
		for _, imported := range domainImportsOfFile(t, file) {
			if imported != "" {
				subpackages[imported] = true
			}
		}
		if len(subpackages) < 2 {
			t.Errorf("%s imports %d domain subpackage(s); a service that stays in one module belongs in that module", file, len(subpackages))
		}
	}
}

func TestTemplateパッケージはtext_templateを別名texttemplateでimportする(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("template", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range parsed.Imports {
			if spec.Path.Value == `"text/template"` && (spec.Name == nil || spec.Name.Name != "texttemplate") {
				t.Errorf("%s imports text/template without the texttemplate alias", file)
			}
		}
	}
}

func TestDomain_AC1_サブパッケージのimportは依存の向きに従う(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		allowed, known := allowedDomainImports[name]
		if !known {
			t.Errorf("subpackage %s has no declared dependency direction", name)
			continue
		}
		found[name] = true
		for _, imported := range domainImportsOf(t, name) {
			if imported != "" && !contains(allowed, imported) {
				t.Errorf("%s imports %s, which its dependency direction does not allow", name, imported)
			}
		}
	}
	for name := range allowedDomainImports {
		if !found[name] {
			t.Errorf("subpackage %s is missing", name)
		}
	}
}

func TestDomain_AC5_cellとagentにはコメントがない(t *testing.T) {
	for _, dir := range []string{"cell", "agent"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			for _, group := range parsed.Comments {
				for _, comment := range group.List {
					if !strings.HasPrefix(comment.Text, "//go:") {
						t.Errorf("%s has a comment: %s", file, comment.Text)
					}
				}
			}
		}
	}
}

func domainImportsOf(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var imports []string
	for _, file := range files {
		imports = append(imports, domainImportsOfFile(t, file)...)
	}
	return imports
}

func domainImportsOfFile(t *testing.T, file string) []string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	var imports []string
	for _, spec := range parsed.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		if path == domainImportPath {
			imports = append(imports, "")
		} else if sub, ok := strings.CutPrefix(path, domainImportPath+"/"); ok {
			imports = append(imports, sub)
		}
	}
	return imports
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
