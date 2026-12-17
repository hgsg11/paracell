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

func TestBuildConfig_リポジトリにfactoryがなくCIとリリースとNixとDependabotにその設定がない(t *testing.T) {
	if _, err := os.Stat("../../factory"); !os.IsNotExist(err) {
		t.Errorf("factory/ exists (stat error: %v)", err)
	}
	for _, file := range []string{
		".github/workflows/test.yml",
		".github/workflows/release.yml",
		".goreleaser.yml",
		"flake.nix",
		".github/dependabot.yml",
	} {
		content, err := os.ReadFile("../../" + file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(content), "factory") {
			t.Errorf("%s still mentions the factory", file)
		}
	}
}

func TestReadme_ソフトウェアファクトリーの節はparacell_factoryのリポジトリにリンクする(t *testing.T) {
	content, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(string(content), "## ソフトウェアファクトリー\n")
	section, _, _ := strings.Cut(rest, "\n## ")

	if !found || !strings.Contains(section, "https://github.com/hgsg11/paracell-factory") || strings.Contains(section, "factory/README.md") {
		t.Fatalf("the software factory section does not link to hgsg11/paracell-factory:\n%s", section)
	}
}
