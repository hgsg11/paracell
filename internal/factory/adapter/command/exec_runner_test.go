package command

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEnvironment_AC3_指定した変数だけを除く(t *testing.T) {
	current := []string{"PATH=/bin", "PARACELL_CELL=12", "PARACELL_CELL_NAME=x", "HOME=/home/a"}

	got := environment(current, []string{"PARACELL_CELL"})

	if want := []string{"PATH=/bin", "PARACELL_CELL_NAME=x", "HOME=/home/a"}; !slices.Equal(got, want) {
		t.Fatalf("environment = %v, want %v", got, want)
	}
}

func TestOutput_AC3_標準入力を渡し標準出力を返す(t *testing.T) {
	output, err := ExecRunner{}.Output(context.Background(), Command{Name: "sh", Args: []string{"-c", "cat"}, Stdin: "comment body"})

	if err != nil || output != "comment body" {
		t.Fatalf("Output = %q, %v; want the stdin echoed", output, err)
	}
}

func TestOutput_AC3_失敗したら標準エラーをエラーに含める(t *testing.T) {
	output, err := ExecRunner{}.Output(context.Background(), Command{Name: "sh", Args: []string{"-c", "echo partial; echo no pull requests found >&2; exit 1"}})

	if err == nil || !strings.Contains(err.Error(), "no pull requests found") {
		t.Fatalf("error = %v, want it to contain the stderr", err)
	}
	if output != "partial\n" {
		t.Fatalf("output = %q, want the stdout so far", output)
	}
}

func TestOutput_AC3_作業ディレクトリと除いた環境変数で動かす(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PARACELL_CELL", "12")

	output, err := ExecRunner{}.Output(context.Background(), Command{Dir: dir, Name: "sh", Args: []string{"-c", "pwd -P; echo \"cell=${PARACELL_CELL-unset}\""}, UnsetEnv: []string{"PARACELL_CELL"}})

	if err != nil || !strings.HasSuffix(output, "cell=unset\n") {
		t.Fatalf("Output = %q, %v; want PARACELL_CELL unset", output, err)
	}
	if lines := strings.Split(output, "\n"); lines[0] != dir {
		t.Fatalf("working directory = %q, want %q", lines[0], dir)
	}
}
