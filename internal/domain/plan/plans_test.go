package plan

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func planOf(t *testing.T, ticketID string, modify []string, create []string) Plan {
	t.Helper()
	var modifyPaths, createPaths []WorkspacePath
	for _, value := range modify {
		modifyPaths = append(modifyPaths, mustPath(t, value))
	}
	for _, value := range create {
		createPaths = append(createPaths, mustPath(t, value))
	}
	return mustPlan(t, ticketID, modifyPaths, createPaths)
}

func existingOf(t *testing.T, values ...string) ExistingPaths {
	t.Helper()
	var paths []WorkspacePath
	for _, value := range values {
		paths = append(paths, mustPath(t, value))
	}
	return NewExistingPaths(paths)
}

func addTest(t *testing.T, plans *Plans, ticketID string, modify []string, create []string, existing ...string) Plan {
	t.Helper()
	added, err := plans.Add(planOf(t, ticketID, modify, create), existingOf(t, existing...))
	if err != nil {
		t.Fatal(err)
	}
	return added
}

func ticketsOf(plans []Plan) []string {
	var ids []string
	for _, p := range plans {
		ids = append(ids, p.TicketID)
	}
	return ids
}

func TestPlansAddは順番を採番してPlanを足す(t *testing.T) {
	plans := NewPlans()

	first := addTest(t, &plans, "t1", []string{"a.go"}, nil, "a.go")
	second := addTest(t, &plans, "t2", nil, []string{"b.go"})

	if first.Sequence != 1 || second.Sequence != 2 || len(plans.Items) != 2 {
		t.Fatalf("items = %#v", plans.Items)
	}
	plans.Release("t2")
	third := addTest(t, &plans, "t3", nil, []string{"c.go"})
	if third.Sequence != 2 {
		t.Fatalf("sequence after release = %d, want the next after the remaining plans", third.Sequence)
	}
}

func TestPlansAdd_AC2_modifyはディスクか前のPlanのcreateにあれば通る(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", nil, []string{"new.go"})

	addTest(t, &plans, "t2", []string{"new.go", "disk.go"}, nil, "disk.go")
	_, err := plans.Add(planOf(t, "t3", []string{"missing.go"}, nil), existingOf(t))

	if err == nil || !strings.Contains(err.Error(), `modify "missing.go"`) {
		t.Fatalf("modify of a missing path: error = %v", err)
	}
	if got := ticketsOf(plans.Items); !reflect.DeepEqual(got, []string{"t1", "t2"}) {
		t.Fatalf("plans after rejection = %v", got)
	}
}

func TestPlansAdd_AC2_createはディスクにも他のPlanのcreateにもなければ通る(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", nil, []string{"new.go"})

	_, onDisk := plans.Add(planOf(t, "t2", nil, []string{"disk.go"}), existingOf(t, "disk.go"))
	_, declared := plans.Add(planOf(t, "t3", nil, []string{"new.go"}), existingOf(t))

	if onDisk == nil {
		t.Fatal("create of a path on disk accepted")
	}
	if declared == nil {
		t.Fatal("create of a path another plan creates accepted")
	}
}

func TestPlansAdd_AC2_違反をまとめて1つのエラーで返しPlansを変えない(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", nil, []string{"queued.go"})
	before := append([]Plan(nil), plans.Items...)

	_, err := plans.Add(planOf(t, "t2", []string{"missing.go"}, []string{"disk.go", "queued.go"}), existingOf(t, "disk.go"))

	if err == nil {
		t.Fatal("invalid plan accepted")
	}
	for _, want := range []string{`modify "missing.go"`, `create "disk.go"`, `create "queued.go"`, "by ticket t1"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not mention %q", err, want)
		}
	}
	if !reflect.DeepEqual(plans.Items, before) {
		t.Fatalf("rejected plan changed the plans: %#v", plans.Items)
	}
}

func TestPlansAdd_AC2_1チケットに2つ目のPlanを拒否する(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", nil, []string{"a.go"})

	_, err := plans.Add(planOf(t, "t1", nil, []string{"b.go"}), existingOf(t))

	if err == nil || len(plans.Items) != 1 {
		t.Fatalf("error = %v, items = %#v", err, plans.Items)
	}
}

func TestPlansIsStartable_AC3_前にあってパスが重なるPlanが残る間は偽になる(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", []string{"a.go"}, nil, "a.go")
	addTest(t, &plans, "t2", []string{"a.go", "b.go"}, nil, "a.go", "b.go")
	addTest(t, &plans, "t3", []string{"c.go"}, nil, "c.go")

	blockedBefore := plans.IsStartable("t2")
	blockers := plans.Blockers("t2")
	plans.Release("t1")
	blockedAfter := plans.IsStartable("t2")

	if blockedBefore || !reflect.DeepEqual(ticketsOf(blockers), []string{"t1"}) {
		t.Fatalf("t2 startable = %v, blockers = %v", blockedBefore, ticketsOf(blockers))
	}
	if !blockedAfter || !plans.IsStartable("t3") {
		t.Fatal("plans without earlier overlapping plans are not startable")
	}
	if plans.IsStartable("missing") {
		t.Fatal("a ticket without a plan is startable")
	}
}

func TestPlansIsStartable_AC3_後ろのPlanは前のPlanを止めない(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", []string{"a.go"}, nil, "a.go")
	addTest(t, &plans, "t2", []string{"a.go"}, nil, "a.go")

	if !plans.IsStartable("t1") || plans.IsStartable("t2") {
		t.Fatalf("t1 = %v, t2 = %v", plans.IsStartable("t1"), plans.IsStartable("t2"))
	}
}

func TestPlansBlockersは前にあって重なるPlanをすべてSequence順に返し重ならないPlanを含めない(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", []string{"a.go"}, nil, "a.go")
	addTest(t, &plans, "t2", []string{"b.go"}, nil, "b.go")
	addTest(t, &plans, "t3", []string{"c.go"}, nil, "c.go")
	addTest(t, &plans, "t4", []string{"a.go", "b.go"}, nil, "a.go", "b.go")
	reversed := Plans{Items: []Plan{plans.Items[3], plans.Items[2], plans.Items[1], plans.Items[0]}, Version: 1}
	restored, err := PlansFactory{}.Restore([]RestoredPlan{
		{TicketID: "t4", Modify: []string{"a.go", "b.go"}, Sequence: 4},
		{TicketID: "t3", Modify: []string{"c.go"}, Sequence: 3},
		{TicketID: "t2", Modify: []string{"b.go"}, Sequence: 2},
		{TicketID: "t1", Modify: []string{"a.go"}, Sequence: 1},
	}, 1)
	if err != nil {
		t.Fatal(err)
	}

	added := ticketsOf(plans.Blockers("t4"))
	fromReversed := ticketsOf(reversed.Blockers("t4"))
	fromRestored := ticketsOf(restored.Blockers("t4"))

	for name, got := range map[string][]string{"added": added, "reversed items": fromReversed, "restored": fromRestored} {
		if !reflect.DeepEqual(got, []string{"t1", "t2"}) {
			t.Fatalf("%s: blockers = %v, want [t1 t2]", name, got)
		}
	}
}

func TestPlansのAddとWithdrawとReleaseは前に持っていたItemsを書き換えない(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", []string{"a.go"}, nil, "a.go")
	addTest(t, &plans, "t2", nil, []string{"b.go"})
	addTest(t, &plans, "t3", []string{"c.go"}, nil, "c.go")
	held := plans.Items
	want := []Plan{planOf(t, "t1", []string{"a.go"}, nil), planOf(t, "t2", nil, []string{"b.go"}), planOf(t, "t3", []string{"c.go"}, nil)}
	for i := range want {
		want[i].Sequence = uint64(i + 1)
	}

	addTest(t, &plans, "t4", []string{"d.go"}, nil, "d.go")
	if err := plans.Withdraw("t1"); err != nil {
		t.Fatal(err)
	}
	plans.Release("t2")

	if !reflect.DeepEqual(held, want) {
		t.Fatalf("held items changed: %#v", held)
	}
	if !reflect.DeepEqual(ticketsOf(plans.Items), []string{"t3", "t4"}) {
		t.Fatalf("items = %v", ticketsOf(plans.Items))
	}
}

func TestPlansDependentsは自分のcreateをmodifyする後のPlanを返す(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", nil, []string{"new.go"})
	addTest(t, &plans, "t2", []string{"new.go"}, nil)
	addTest(t, &plans, "t3", []string{"other.go"}, nil, "other.go")

	dependents := plans.Dependents("t1")

	if !reflect.DeepEqual(ticketsOf(dependents), []string{"t2"}) {
		t.Fatalf("dependents = %v", ticketsOf(dependents))
	}
	if len(plans.Dependents("t2")) != 0 {
		t.Fatal("a plan that creates nothing has dependents")
	}
}

func TestPlansWithdraw_AC4_依存するPlanがあると拒否してPlansを変えない(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", nil, []string{"new.go"})
	addTest(t, &plans, "t2", []string{"new.go"}, nil)
	before := append([]Plan(nil), plans.Items...)

	err := plans.Withdraw("t1")

	if !errors.Is(err, ErrHasDependents) || !strings.Contains(err.Error(), "t1") {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(plans.Items, before) {
		t.Fatalf("rejected withdraw changed the plans: %#v", plans.Items)
	}
}

func TestPlansWithdraw_AC4_依存がなければPlanを外す(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", nil, []string{"new.go"})
	addTest(t, &plans, "t2", []string{"new.go"}, nil)

	err := plans.Withdraw("t2")

	if err != nil || !reflect.DeepEqual(ticketsOf(plans.Items), []string{"t1"}) {
		t.Fatalf("error = %v, items = %v", err, ticketsOf(plans.Items))
	}
	if err := plans.Withdraw("missing"); err != nil {
		t.Fatalf("withdraw of a missing plan = %v", err)
	}
}

func TestPlansReleaseは依存があっても検査せずに外す(t *testing.T) {
	plans := NewPlans()
	addTest(t, &plans, "t1", nil, []string{"new.go"})
	addTest(t, &plans, "t2", []string{"new.go"}, nil)

	plans.Release("t1")

	if !reflect.DeepEqual(ticketsOf(plans.Items), []string{"t2"}) || !plans.IsStartable("t2") {
		t.Fatalf("items = %v", ticketsOf(plans.Items))
	}
}

func TestPlansFactoryRestoreは保存値を検証してSequence順に戻す(t *testing.T) {
	plans, err := PlansFactory{}.Restore([]RestoredPlan{
		{TicketID: "t2", Modify: []string{"b.go"}, Sequence: 5},
		{TicketID: "t1", Create: []string{"a.go"}, Sequence: 2},
	}, 4)

	if err != nil {
		t.Fatal(err)
	}
	if plans.Version != 4 || !reflect.DeepEqual(ticketsOf(plans.Items), []string{"t1", "t2"}) || plans.Items[1].Sequence != 5 {
		t.Fatalf("plans = %#v", plans)
	}
	for name, raw := range map[string][]RestoredPlan{
		"duplicate ticket":   {{TicketID: "t1", Create: []string{"a.go"}, Sequence: 1}, {TicketID: "t1", Create: []string{"b.go"}, Sequence: 2}},
		"duplicate sequence": {{TicketID: "t1", Create: []string{"a.go"}, Sequence: 1}, {TicketID: "t2", Create: []string{"b.go"}, Sequence: 1}},
		"no sequence":        {{TicketID: "t1", Create: []string{"a.go"}}},
		"no path":            {{TicketID: "t1", Sequence: 1}},
		"bad path":           {{TicketID: "t1", Create: []string{"/abs.go"}, Sequence: 1}},
	} {
		if _, err := (PlansFactory{}).Restore(raw, 1); err == nil {
			t.Fatalf("%s: invalid plans accepted", name)
		}
	}
	if _, err := (PlansFactory{}).Restore([]RestoredPlan{{TicketID: "t1", Create: []string{"a.go"}, Sequence: 1}}, 0); err == nil {
		t.Fatal("stored plans without a version accepted")
	}
}
