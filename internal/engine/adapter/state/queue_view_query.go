package state

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/plan"
	"github.com/hgsg11/paracell/internal/engine/domain/service"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
	"github.com/hgsg11/paracell/internal/engine/query"
	"github.com/hgsg11/paracell/internal/engine/usecase"
)

var _ query.QueueViewQuery = SQLiteCellAdapter{}

func (a SQLiteCellAdapter) ListQueueViews(ctx context.Context) ([]query.QueueView, error) {
	set, err := a.loadForQuery(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]query.QueueView, 0, len(set.Plans.Items))
	for _, item := range set.Plans.Items {
		planned, err := plannedTicket(set.Tickets, item.TicketID)
		if err != nil {
			return nil, err
		}
		view := query.QueueView{
			Issue: planned.Issue, Title: planned.Title, State: query.QueueStateRunning,
			Modify: pathValues(item.Modify), Create: pathValues(item.Create),
		}
		if !service.IsTicketStartedService(planned, set.Groups) {
			view.State = query.QueueStateWaiting
			for _, blocker := range set.Plans.Blockers(item.TicketID) {
				blocking, err := plannedTicket(set.Tickets, blocker.TicketID)
				if err != nil {
					return nil, err
				}
				view.BlockedBy = append(view.BlockedBy, blocking.Issue)
			}
		}
		views = append(views, view)
	}
	return views, nil
}

func (a SQLiteCellAdapter) ListPlannedPaths(ctx context.Context, prefix string) ([]query.PlannedPathView, error) {
	set, err := a.loadForQuery(ctx)
	if err != nil {
		return nil, err
	}
	var views []query.PlannedPathView
	for _, item := range set.Plans.Items {
		planned, err := plannedTicket(set.Tickets, item.TicketID)
		if err != nil {
			return nil, err
		}
		for _, kind := range []struct {
			name  string
			paths []plan.WorkspacePath
		}{{query.PlannedPathModify, item.Modify}, {query.PlannedPathCreate, item.Create}} {
			for _, path := range kind.paths {
				if strings.HasPrefix(path.Value, prefix) {
					views = append(views, query.PlannedPathView{Kind: kind.name, Path: path.Value, Issue: planned.Issue, Title: planned.Title})
				}
			}
		}
	}
	sort.SliceStable(views, func(i, j int) bool { return views[i].Path < views[j].Path })
	return views, nil
}

func plannedTicket(tickets []ticket.DevelopmentTicket, ticketID string) (ticket.DevelopmentTicket, error) {
	found, ok := ticket.FindTicket(tickets, ticketID)
	if !ok {
		return ticket.DevelopmentTicket{}, fmt.Errorf("ticket %q of plan: %w", ticketID, domain.ErrNotFound)
	}
	return found, nil
}

func (a SQLiteCellAdapter) loadForQuery(ctx context.Context) (usecase.CellSet, error) {
	db, err := a.open(ctx)
	if err != nil {
		return usecase.CellSet{}, err
	}
	defer db.Close()
	return loadCells(ctx, db)
}

func pathValues(paths []plan.WorkspacePath) []string {
	values := make([]string, 0, len(paths))
	for _, path := range paths {
		values = append(values, path.Value)
	}
	return values
}
