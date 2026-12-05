package output

import (
	"fmt"
	"strings"
)

type SyncResult struct {
	Merged      []string
	Excluded    []string
	Undecided   []string
	Held        []HeldCell
	Cleaned     []string
	CleanFailed []FailedClean
	Started     []string
	Failed      []FailedStart
}

type HeldCell struct {
	Cell   string
	Reason string
}

// FailedClean is a merged Cell whose clean failed and why.
type FailedClean struct {
	Cell   string
	Reason string
}

// FailedStart is a queued issue whose fork failed and why.
type FailedStart struct {
	Issue  string
	Reason string
}

func FormatSyncResult(result SyncResult) string {
	var b strings.Builder
	for _, cell := range result.Merged {
		fmt.Fprintf(&b, "merged %s\n", cell)
	}
	for _, cell := range result.Excluded {
		fmt.Fprintf(&b, "excluded %s\n", cell)
	}
	for _, cell := range result.Undecided {
		fmt.Fprintf(&b, "undecided %s: PRs are partly merged and partly closed; run paracell merged %s or paracell abandon %s\n", cell, cell, cell)
	}
	for _, held := range result.Held {
		fmt.Fprintf(&b, "undecided %s: PRs are closed but %s; a person decides\n", held.Cell, held.Reason)
	}
	for _, cell := range result.Cleaned {
		fmt.Fprintf(&b, "cleaned %s\n", cell)
	}
	for _, failed := range result.CleanFailed {
		fmt.Fprintf(&b, "clean failed %s: %s\n", failed.Cell, failed.Reason)
	}
	for _, issue := range result.Started {
		fmt.Fprintf(&b, "started %s\n", issue)
	}
	for _, failed := range result.Failed {
		fmt.Fprintf(&b, "failed %s: %s\n", failed.Issue, failed.Reason)
	}
	if b.Len() == 0 {
		return "nothing to sync\n"
	}
	return b.String()
}
