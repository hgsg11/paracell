package main_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/app"
)

func TestBuildConfig_AC2_ldflagsはinternal_appパッケージのバージョン変数に値を埋め込む(t *testing.T) {
	appPackage := reflect.TypeOf(app.Command{}).PkgPath()
	_ = []*string{&app.Version, &app.Commit, &app.BuildDate}
	expected := map[string][]string{
		"flake.nix":       {"Version"},
		".goreleaser.yml": {"Version", "Commit", "BuildDate"},
	}
	for file, names := range expected {
		content, err := os.ReadFile("../../" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			flag := "-X " + appPackage + "." + name + "="
			if !strings.Contains(string(content), flag) {
				t.Errorf("%s does not contain %q", file, flag)
			}
		}
	}
}

func TestBuildConfig_AC11_CIとリリースは両方のモジュールをテストしparacell_factoryもビルドする(t *testing.T) {
	expected := map[string][]string{
		".github/workflows/test.yml":    {"working-directory: factory\n        run: go test ./..."},
		".github/workflows/release.yml": {"working-directory: factory\n        run: go test ./..."},
		".goreleaser.yml":               {"dir: factory", "main: ./cmd/paracell-factory", "binary: paracell-factory"},
		"flake.nix":                     {`modRoot = "factory";`, `subPackages = [ "cmd/paracell-factory" ];`},
		".github/dependabot.yml":        {"directory: /factory"},
	}
	for file, fragments := range expected {
		content, err := os.ReadFile("../../" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, fragment := range fragments {
			if !strings.Contains(string(content), fragment) {
				t.Errorf("%s does not contain %q", file, fragment)
			}
		}
	}
}
