package service

import (
	"reflect"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/plan"
	"github.com/hgsg11/paracell/internal/domain/ticket"
)

func mustPath(t *testing.T, value string) plan.WorkspacePath {
	t.Helper()
	path, err := plan.NewWorkspacePath(value)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func addPlan(t *testing.T, plans *plan.Plans, ticketID string, modify ...string) {
	t.Helper()
	var paths []plan.WorkspacePath
	for _, value := range modify {
		paths = append(paths, mustPath(t, value))
	}
	item, err := plan.NewPlan(ticketID, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plans.Add(item, plan.NewExistingPaths(paths)); err != nil {
		t.Fatal(err)
	}
}

func TestSelectStartableTicketsServiceは実装待機で開始できるチケットをSequence順に返す(t *testing.T) {
	plans := plan.NewPlans()
	addPlan(t, &plans, "running", "a.go")
	addPlan(t, &plans, "blocked", "a.go")
	addPlan(t, &plans, "second", "c.go")
	addPlan(t, &plans, "first", "b.go")
	tickets := []ticket.DevelopmentTicket{
		{ID: "first", Issue: "4", Status: ticket.Waiting},
		{ID: "second", Issue: "3", Status: ticket.Waiting},
		{ID: "blocked", Issue: "2", Status: ticket.Waiting},
		{ID: "running", Issue: "1", Status: ticket.Implementing},
		{ID: "without-plan", Issue: "5", Status: ticket.Waiting},
	}

	startable := SelectStartableTicketsService(tickets, plans)

	var ids []string
	for _, t := range startable {
		ids = append(ids, t.ID)
	}
	if !reflect.DeepEqual(ids, []string{"second", "first"}) {
		t.Fatalf("startable = %v", ids)
	}
}
