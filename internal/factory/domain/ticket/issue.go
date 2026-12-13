package ticket

import (
	"slices"
	"sort"
	"time"
)

type Issue struct {
	Number    string
	Column    string
	State     IssueState
	Labels    Labels
	CreatedAt time.Time
}

type Labels []string

func (l Labels) Has(label string) bool {
	return label != "" && slices.Contains(l, label)
}

func (i Issue) IsOpen() bool {
	return i.State == IssueOpen
}

func (i Issue) IsClosedAsNotPlanned() bool {
	return i.State == IssueClosedAsNotPlanned
}

type Issues []Issue

func (issues Issues) QueueCandidates(registered RegisteredTickets, readyColumn string, failureLabel string) Issues {
	var candidates Issues
	for _, issue := range issues {
		if !issue.IsOpen() || issue.Column != readyColumn || registered.Contains(issue.Number) || issue.Labels.Has(failureLabel) {
			continue
		}
		candidates = append(candidates, issue)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].CreatedAt.Before(candidates[j].CreatedAt)
	})
	return candidates
}

func (issues Issues) WithdrawnTickets(registered RegisteredTickets, columns BoardColumns) []string {
	waiting := registered.WaitingIssues()
	var withdrawn []string
	for _, issue := range issues {
		if issue.IsOpen() && slices.Contains(waiting, issue.Number) && columns.IsWithdrawal(issue.Column) {
			withdrawn = append(withdrawn, issue.Number)
		}
	}
	return withdrawn
}

func (issues Issues) NotPlannedTickets(registered RegisteredTickets, failureLabel string) []string {
	var notPlanned []string
	for _, issue := range issues {
		if issue.IsClosedAsNotPlanned() && registered.Contains(issue.Number) && !issue.Labels.Has(failureLabel) {
			notPlanned = append(notPlanned, issue.Number)
		}
	}
	return notPlanned
}

func (issues Issues) NotPlannedCards(registered RegisteredTickets, columns BoardColumns) []string {
	var notPlanned []string
	for _, issue := range issues {
		if issue.IsClosedAsNotPlanned() && !registered.Contains(issue.Number) && !columns.IsFinal(issue.Column) {
			notPlanned = append(notPlanned, issue.Number)
		}
	}
	return notPlanned
}
