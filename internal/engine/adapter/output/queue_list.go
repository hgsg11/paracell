package output

import (
	"fmt"
	"strings"

	"github.com/hgsg11/paracell/internal/engine/query"
)

func FormatWaitingQueue(entries []query.QueueView) string {
	var b strings.Builder
	for _, entry := range entries {
		if entry.State != query.QueueStateWaiting {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("WAITING\tTITLE\tBLOCKED_BY\n")
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\n", entry.Issue, singleLine(entry.Title, maxTitleWidth), orDash(strings.Join(entry.BlockedBy, ",")))
	}
	return b.String()
}

func FormatPlannedPaths(paths []query.PlannedPathView) string {
	var b strings.Builder
	b.WriteString("KIND\tPATH\tISSUE\tTITLE\n")
	for _, path := range paths {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\n", path.Kind, path.Path, path.Issue, singleLine(path.Title, maxTitleWidth))
	}
	return b.String()
}

func FormatEnqueueResult(issue string, blockedBy []string) string {
	if len(blockedBy) == 0 {
		return fmt.Sprintf("ready %s (paracell start %s starts it)\n", issue, issue)
	}
	return fmt.Sprintf("waiting %s for %s\n", issue, strings.Join(blockedBy, ", "))
}

func orDash(value string) string {
	if value == "" {
		return "-"
	}
	return value
}
