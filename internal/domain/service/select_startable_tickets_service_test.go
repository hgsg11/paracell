package service

import (
	"reflect"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func addPlan(t *testing.T, plans *plan.Plans, ticketID string, modify ...string) {
	t.Helper()
	item, err := plan.NewPlan(ticketID, modify, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plans.Add(item, plan.NewExistingPaths(item.Modify)); err != nil {
		t.Fatal(err)
	}
}

func TestSelectStartableTicketsService_AC1_CellGroupがなく開始できるチケットをSequence順に返す(t *testing.T) {
	plans := plan.NewPlans()
	addPlan(t, &plans, "running", "a.go")
	addPlan(t, &plans, "blocked", "a.go")
	addPlan(t, &plans, "second", "c.go")
	addPlan(t, &plans, "first", "b.go")
	tickets := []ticket.DevelopmentTicket{
		{ID: "first", Issue: "4"},
		{ID: "second", Issue: "3"},
		{ID: "blocked", Issue: "2"},
		{ID: "running", Issue: "1"},
		{ID: "without-plan", Issue: "5"},
	}
	groups := []cell.CellGroup{newTicketGroup(t, "g1", "1", "running")}

	startable := SelectStartableTicketsService(tickets, groups, plans)

	var ids []string
	for _, t := range startable {
		ids = append(ids, t.ID)
	}
	if !reflect.DeepEqual(ids, []string{"second", "first"}) {
		t.Fatalf("startable = %v", ids)
	}
}
