package output

import (
	"fmt"
	"strings"
)

type SyncResult struct {
	Started []string
	Failed  []FailedStart
}

// FailedStart is a queued issue whose fork failed and why.
type FailedStart struct {
	Issue  string
	Reason string
}

func FormatSyncResult(result SyncResult) string {
	var b strings.Builder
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
