// Package query holds read models for displaying Cells. It does not depend on
// the domain, use case, or adapter packages.
package query

import "context"

type CellView struct {
	Name           string
	Label          string
	Template       string
	Status         string
	Progress       string
	Finished       bool
	CreationStatus string
	FailedStage    string
	LastError      string
	PullRequests   []string
	NeedsDecision  bool
}

// CellViewQuery lists Cells in their persisted order without restoring domain models.
type CellViewQuery interface {
	ListCellViews(ctx context.Context) ([]CellView, error)
}
