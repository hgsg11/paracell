package service

import (
	"errors"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/plan"
	"github.com/hgsg11/paracell/internal/engine/domain/queue"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

func queuedTicketFixture(t *testing.T) ([]ticket.DevelopmentTicket, plan.Plans, []queue.QueueEntry) {
	t.Helper()
	queued := mustTicket(t, "t1", "1", "title")
	declared := mustPlan(t, "t1", []string{"a.go"}, []string{"b.go"})
	plans := plan.NewPlans()
	if _, err := plans.Add(declared, plan.NewExistingPaths(declared.Modify)); err != nil {
		t.Fatal(err)
	}
	request := mustForkRequest(t, "feat", "fix", "codex")
	entry, err := queue.NewQueueEntry("e1", "t1", request)
	if err != nil {
		t.Fatal(err)
	}
	return []ticket.DevelopmentTicket{queued}, plans, []queue.QueueEntry{entry}
}

func mustTicket(t *testing.T, id string, issue string, title string) ticket.DevelopmentTicket {
	t.Helper()
	created, err := ticket.NewDevelopmentTicket(id, issue, title)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func mustPlan(t *testing.T, ticketID string, modify []string, create []string) plan.Plan {
	t.Helper()
	declared, err := plan.NewPlan(ticketID, modify, create)
	if err != nil {
		t.Fatal(err)
	}
	return declared
}

func mustForkRequest(t *testing.T, templateName string, prefix string, command string) queue.ForkRequest {
	t.Helper()
	request, err := queue.NewForkRequest(templateName, prefix, command)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func TestFindSameQueuedTicketService_AC2_同じissueとタイトルとPlanとフォーク設定のチケットを見つける(t *testing.T) {
	tickets, plans, entries := queuedTicketFixture(t)
	requested := mustTicket(t, "t9", "1", " title ")
	declared := mustPlan(t, "t9", []string{"./a.go"}, []string{"b.go"})
	request := mustForkRequest(t, "feat", "fix", "codex")

	found, ok, err := FindSameQueuedTicketService(tickets, plans, entries, requested, declared, request)

	if err != nil || !ok || found != tickets[0] {
		t.Fatalf("found = %#v, ok = %v, err = %v", found, ok, err)
	}
}

func TestFindSameQueuedTicketService_AC2_issueかタイトルかPlanかフォーク設定が違えば見つけない(t *testing.T) {
	tickets, plans, entries := queuedTicketFixture(t)
	sameTicket := mustTicket(t, "t9", "1", "title")
	samePlan := mustPlan(t, "t9", []string{"a.go"}, []string{"b.go"})
	sameRequest := mustForkRequest(t, "feat", "fix", "codex")
	cases := map[string]struct {
		requested ticket.DevelopmentTicket
		declared  plan.Plan
		request   queue.ForkRequest
	}{
		"issue":    {mustTicket(t, "t9", "2", "title"), samePlan, sameRequest},
		"title":    {mustTicket(t, "t9", "1", "other"), samePlan, sameRequest},
		"plan":     {sameTicket, mustPlan(t, "t9", []string{"a.go"}, nil), sameRequest},
		"template": {sameTicket, samePlan, mustForkRequest(t, "other", "fix", "codex")},
		"prefix":   {sameTicket, samePlan, mustForkRequest(t, "feat", "", "codex")},
		"command":  {sameTicket, samePlan, mustForkRequest(t, "feat", "fix", "")},
	}
	for name, input := range cases {
		_, ok, err := FindSameQueuedTicketService(tickets, plans, entries, input.requested, input.declared, input.request)

		if err != nil || ok {
			t.Fatalf("%s: different request found a queued ticket, ok = %v, err = %v", name, ok, err)
		}
	}
}

func TestFindSameQueuedTicketService_AC2_チケットとPlanがあってQueueEntryがなければNotFoundを返す(t *testing.T) {
	tickets, plans, _ := queuedTicketFixture(t)
	requested := mustTicket(t, "t9", "1", "title")
	declared := mustPlan(t, "t9", []string{"a.go"}, []string{"b.go"})
	request := mustForkRequest(t, "feat", "fix", "codex")

	_, ok, err := FindSameQueuedTicketService(tickets, plans, nil, requested, declared, request)

	if ok || !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ok = %v, err = %v", ok, err)
	}
}
