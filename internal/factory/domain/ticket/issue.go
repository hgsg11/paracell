package ticket

import (
	"slices"
	"sort"
	"time"
)

type Issue struct {
	Number    string
	Labels    []string
	CreatedAt time.Time
}

func (i Issue) HasLabel(label string) bool {
	return label != "" && slices.Contains(i.Labels, label)
}

type Issues []Issue

func (issues Issues) QueueCandidates(registered RegisteredTickets, failedLabel string) Issues {
	var candidates Issues
	for _, issue := range issues {
		if registered.Contains(issue.Number) || issue.HasLabel(failedLabel) {
			continue
		}
		candidates = append(candidates, issue)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].CreatedAt.Before(candidates[j].CreatedAt)
	})
	return candidates
}
