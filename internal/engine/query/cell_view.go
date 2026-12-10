// Package query holds read models for displaying Cells. It does not depend on
// the domain, use case, or adapter packages.
package query

import "context"

type CellView struct {
	Name           string
	Directory      string
	Label          string
	Template       string
	Status         string
	CreationStatus string
	FailedStage    string
	LastError      string
}

// CellViewQuery lists Cells in their persisted order without restoring domain models.
type CellViewQuery interface {
	ListCellViews(ctx context.Context) ([]CellView, error)
}
