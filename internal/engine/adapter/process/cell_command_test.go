package process

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

func newCellResource(workingDirectory string) cell.WorkspaceResource {
	return cell.NewWorkspaceResource("myapp-123", "123", "myapp", "123", workingDirectory, nil)
}

func newCellDirectory(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, ".paracell", "cells", "123")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func physicalPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(strings.TrimSpace(path))
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestRunInCell_AC1_Cellの作業ディレクトリでコマンドを動かす(t *testing.T) {
	root := t.TempDir()
	cellDirectory := newCellDirectory(t, root)
	absolute := t.TempDir()
	cases := map[string]struct {
		workingDirectory string
		want             string
	}{
		"Rootからの相対":     {workingDirectory: ".paracell/cells/123", want: cellDirectory},
		"絶対パス":          {workingDirectory: absolute, want: absolute},
		"sourceのないCell": {workingDirectory: ".", want: root},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var stdout bytes.Buffer
			adapter := NewCellCommandAdapter(root, strings.NewReader(""), &stdout, io.Discard)

			exitCode, started, err := adapter.RunInCell(context.Background(), newCellResource(tc.workingDirectory), []string{"pwd", "-P"})

			if err != nil || !started || exitCode != 0 {
				t.Fatalf("exitCode = %d, started = %v, err = %v", exitCode, started, err)
			}
			if got, want := physicalPath(t, stdout.String()), physicalPath(t, tc.want); got != want {
				t.Fatalf("pwd = %q, want %q", got, want)
			}
		})
	}
}

func TestRunInCell_AC2_呼び出し元の環境にPARACELL_CELLとPARACELL_ROOTを足す(t *testing.T) {
	root := t.TempDir()
	newCellDirectory(t, root)
	t.Setenv("PARACELL_CALLER_VALUE", "kept")
	t.Setenv("PARACELL_CELL", "outer")
	var stdout bytes.Buffer
	adapter := NewCellCommandAdapter(root, strings.NewReader(""), &stdout, io.Discard)

	_, _, err := adapter.RunInCell(context.Background(), newCellResource(".paracell/cells/123"), []string{"env"})

	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(stdout.String(), "\n")
	for _, want := range []string{"PARACELL_CELL=123", "PARACELL_ROOT=" + root, "PARACELL_CALLER_VALUE=kept"} {
		if !containsLine(lines, want) {
			t.Fatalf("env = %q, want line %q", stdout.String(), want)
		}
	}
	if containsLine(lines, "PARACELL_CELL=outer") {
		t.Fatalf("env = %q, want the caller PARACELL_CELL replaced", stdout.String())
	}
}

func containsLine(lines []string, want string) bool {
	for _, line := range lines {
		if line == want {
			return true
		}
	}
	return false
}

func TestRunInCell_AC3_標準入力と標準出力と標準エラーをそのままつなぐ(t *testing.T) {
	root := t.TempDir()
	newCellDirectory(t, root)
	var stdout, stderr bytes.Buffer
	adapter := NewCellCommandAdapter(root, strings.NewReader("from stdin\n"), &stdout, &stderr)

	_, _, err := adapter.RunInCell(context.Background(), newCellResource(".paracell/cells/123"), []string{"sh", "-c", "cat; echo to stderr >&2"})

	if err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "from stdin\n" || stderr.String() != "to stderr\n" {
		t.Fatalf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
	}
}

func TestRunInCell_AC4_コマンドの終了コードを返す(t *testing.T) {
	root := t.TempDir()
	newCellDirectory(t, root)
	adapter := NewCellCommandAdapter(root, strings.NewReader(""), io.Discard, io.Discard)
	for want, command := range map[int][]string{0: {"true"}, 3: {"sh", "-c", "exit 3"}} {
		exitCode, started, err := adapter.RunInCell(context.Background(), newCellResource(".paracell/cells/123"), command)

		if err != nil || !started || exitCode != want {
			t.Fatalf("%v: exitCode = %d, started = %v, err = %v, want %d", command, exitCode, started, err, want)
		}
	}
}

func TestRunInCell_AC4_シグナルで終わったコマンドは128にシグナル番号を足した終了コードを返す(t *testing.T) {
	root := t.TempDir()
	newCellDirectory(t, root)
	adapter := NewCellCommandAdapter(root, strings.NewReader(""), io.Discard, io.Discard)

	exitCode, started, err := adapter.RunInCell(context.Background(), newCellResource(".paracell/cells/123"), []string{"sh", "-c", "kill -KILL $$"})

	if err != nil || !started || exitCode != 128+int(syscall.SIGKILL) {
		t.Fatalf("exitCode = %d, started = %v, err = %v", exitCode, started, err)
	}
}

func TestExitCodeOf_AC4_終わり方を受け取れなかったコマンドは終わったことにせずエラーにする(t *testing.T) {
	waitErr := errors.New("wait failed")

	exitCode, ended, err := exitCodeOf("sh", nil, waitErr)

	if ended || exitCode != 0 || !errors.Is(err, waitErr) || !strings.Contains(err.Error(), "wait for sh") {
		t.Fatalf("exitCode = %d, ended = %v, err = %v", exitCode, ended, err)
	}
}

func TestRunInCell_AC6_始められないコマンドはエラーにする(t *testing.T) {
	root := t.TempDir()
	newCellDirectory(t, root)
	adapter := NewCellCommandAdapter(root, strings.NewReader(""), io.Discard, io.Discard)

	_, started, err := adapter.RunInCell(context.Background(), newCellResource(".paracell/cells/123"), []string{"paracell-command-that-does-not-exist"})

	if err == nil || started || !strings.Contains(err.Error(), "start paracell-command-that-does-not-exist") {
		t.Fatalf("started = %v, err = %v", started, err)
	}
}

func TestRunInCell_AC5_実行中に受けたSIGINTとSIGTERMをコマンドに渡し終わるまで待つ(t *testing.T) {
	for _, sent := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sent.String(), func(t *testing.T) {
			root := t.TempDir()
			newCellDirectory(t, root)
			read, write, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer read.Close()
			adapter := NewCellCommandAdapter(root, nil, write, nil)
			script := `trap 'echo trapped; exit 42' INT TERM; echo ready; while :; do sleep 1 & wait $!; done`
			type result struct {
				exitCode int
				err      error
			}
			done := make(chan result, 1)
			finished := make(chan struct{})
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			t.Cleanup(func() {
				cancel()
				<-finished
			})

			go func() {
				exitCode, _, err := adapter.RunInCell(ctx, newCellResource(".paracell/cells/123"), []string{"sh", "-c", script})
				_ = write.Close()
				done <- result{exitCode: exitCode, err: err}
				close(finished)
			}()
			lines := bufio.NewScanner(read)
			if !lines.Scan() || lines.Text() != "ready" {
				t.Fatalf("first line = %q, want ready", lines.Text())
			}
			if err := syscall.Kill(os.Getpid(), sent); err != nil {
				t.Fatal(err)
			}
			if !lines.Scan() || lines.Text() != "trapped" {
				t.Fatalf("second line = %q, want trapped", lines.Text())
			}
			got := <-done

			if got.err != nil || got.exitCode != 42 {
				t.Fatalf("exitCode = %d, err = %v, want 42", got.exitCode, got.err)
			}
		})
	}
}
