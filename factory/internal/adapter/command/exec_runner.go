package command

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

type Command struct {
	Dir      string
	Name     string
	Args     []string
	Stdin    string
	UnsetEnv []string
}

type ExecRunner struct{}

func (ExecRunner) Output(ctx context.Context, command Command) (string, error) {
	cmd := exec.CommandContext(ctx, command.Name, command.Args...)
	cmd.Dir = command.Dir
	cmd.Env = environment(os.Environ(), command.UnsetEnv)
	cmd.Stdin = strings.NewReader(command.Stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%s %s: %w: %s", command.Name, strings.Join(command.Args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func environment(current []string, unset []string) []string {
	kept := make([]string, 0, len(current))
	for _, entry := range current {
		name, _, _ := strings.Cut(entry, "=")
		if !slices.Contains(unset, name) {
			kept = append(kept, entry)
		}
	}
	return kept
}
