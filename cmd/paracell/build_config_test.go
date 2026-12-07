package main_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/app"
)

func TestBuildConfig_AC2_ldflagsはengineのappパッケージのバージョン変数に値を埋め込む(t *testing.T) {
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
