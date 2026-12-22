package process

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/hgsg11/paracell/internal/engine/domain/cell"
)

type CellCommandAdapter struct {
	Root   string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

func NewCellCommandAdapter(root string, stdin io.Reader, stdout io.Writer, stderr io.Writer) CellCommandAdapter {
	return CellCommandAdapter{Root: root, Stdin: stdin, Stdout: stdout, Stderr: stderr}
}

const signalExitCodeBase = 128

func (a CellCommandAdapter) RunInCell(ctx context.Context, resource cell.WorkspaceResource, command []string) (int, bool, error) {
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Dir = a.workingDirectory(resource)
	cmd.Env = append(cmd.Environ(), "PARACELL_CELL="+resource.CellName(), "PARACELL_ROOT="+a.Root)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = a.Stdin, a.Stdout, a.Stderr
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		return 0, false, fmt.Errorf("start %s: %w", command[0], err)
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	var forwardErr error
	for {
		select {
		case received := <-signals:
			if err := cmd.Process.Signal(received); err != nil && !errors.Is(err, os.ErrProcessDone) {
				forwardErr = errors.Join(forwardErr, fmt.Errorf("forward %s to %s: %w", received, command[0], err))
			}
		case err := <-waited:
			exitCode, ended, waitErr := exitCodeOf(command[0], cmd.ProcessState, err)
			return exitCode, ended, errors.Join(forwardErr, waitErr)
		}
	}
}

func (a CellCommandAdapter) workingDirectory(resource cell.WorkspaceResource) string {
	if filepath.IsAbs(resource.WorkingDirectory()) {
		return resource.WorkingDirectory()
	}
	return filepath.Join(a.Root, resource.WorkingDirectory())
}

func exitCodeOf(name string, state *os.ProcessState, waitErr error) (int, bool, error) {
	if state == nil {
		return 0, false, fmt.Errorf("wait for %s: %w", name, waitErr)
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		waitErr = nil
	}
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return signalExitCodeBase + int(status.Signal()), true, waitErr
	}
	return state.ExitCode(), true, waitErr
}
