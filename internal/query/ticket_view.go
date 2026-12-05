package query

import "context"

type TicketView struct {
	Issue     string
	Title     string
	Status    string
	BlockedBy []string
	Finished  bool
	Cell      *CellView
}

func (v TicketView) HasTicket() bool {
	return v.Status != ""
}

type TicketViewQuery interface {
	ListTicketViews(ctx context.Context) ([]TicketView, error)
}
