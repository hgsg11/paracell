package review

import (
	"errors"
	"fmt"
	"strings"
)

type WorktreeChanges struct {
	WorktreePath string
	Uncommitted  bool
	Committed    bool
}

func RequireCommitted(worktrees []WorktreeChanges) error {
	var dirty []string
	for _, worktree := range worktrees {
		if worktree.Uncommitted {
			dirty = append(dirty, worktree.WorktreePath)
		}
	}
	if len(dirty) > 0 {
		return fmt.Errorf("commit the changes first; uncommitted changes in %s", strings.Join(dirty, ", "))
	}
	return nil
}

func RequireAnyCommits(worktrees []WorktreeChanges) error {
	for _, worktree := range worktrees {
		if worktree.Committed {
			return nil
		}
	}
	return errors.New("no target has commits to review")
}
