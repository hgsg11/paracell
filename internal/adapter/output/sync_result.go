package output

import (
	"fmt"
	"strings"
)

// SyncResult is what one paracell sync did, in the words of the CLI.
type SyncResult struct {
	Merged    []string
	Abandoned []string
	Undecided []string
	Started   []string
	Failed    []FailedStart
}

// FailedStart is a queued issue whose fork failed and why.
type FailedStart struct {
	Issue  string
	Reason string
}

// FormatSyncResult lists the Cells sync finished, the Cells a person decides,
// and the queued issues it started or failed to start, one per line.
func FormatSyncResult(result SyncResult) string {
	var b strings.Builder
	for _, cell := range result.Merged {
		fmt.Fprintf(&b, "merged %s\n", cell)
	}
	for _, cell := range result.Abandoned {
		fmt.Fprintf(&b, "abandoned %s\n", cell)
	}
	for _, cell := range result.Undecided {
		fmt.Fprintf(&b, "undecided %s: PRs are partly merged and partly closed; run paracell merged %s or paracell abandon %s\n", cell, cell, cell)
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
