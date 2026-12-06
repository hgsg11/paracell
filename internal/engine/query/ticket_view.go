package query

import "context"

type TicketView struct {
	Issue     string
	Title     string
	BlockedBy []string
	Cell      *CellView
}

func (v TicketView) HasTicket() bool {
	return v.Issue != ""
}

func (v TicketView) IsStarted() bool {
	return v.Cell != nil
}

type TicketViewQuery interface {
	ListTicketViews(ctx context.Context) ([]TicketView, error)
}
