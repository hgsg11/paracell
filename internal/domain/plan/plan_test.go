package plan

import (
	"reflect"
	"testing"
)

func TestNewPlanは重複を除き両方にあるパスと空の宣言とチケットなしを拒否する(t *testing.T) {
	a, b, c := mustPath(t, "a.go"), mustPath(t, "b.go"), mustPath(t, "c.go")

	plan, err := NewPlan("t1", []WorkspacePath{a, b, a}, []WorkspacePath{c, c})

	if err != nil {
		t.Fatal(err)
	}
	if plan.TicketID != "t1" || plan.Sequence != 0 || !reflect.DeepEqual(plan.Modify, []WorkspacePath{a, b}) || !reflect.DeepEqual(plan.Create, []WorkspacePath{c}) {
		t.Fatalf("plan = %#v", plan)
	}
	if !reflect.DeepEqual(plan.Paths(), []WorkspacePath{a, b, c}) {
		t.Fatalf("paths = %#v", plan.Paths())
	}
	if _, err := NewPlan("t1", []WorkspacePath{a}, []WorkspacePath{a}); err == nil {
		t.Fatal("path in both lists accepted")
	}
	if _, err := NewPlan("t1", nil, nil); err == nil {
		t.Fatal("empty plan accepted")
	}
	if _, err := NewPlan("", []WorkspacePath{a}, nil); err == nil {
		t.Fatal("plan without ticket accepted")
	}
}

func TestPlanOverlapsは種類に関係なく共通のパスで重なる(t *testing.T) {
	a, b, c := mustPath(t, "a.go"), mustPath(t, "b.go"), mustPath(t, "c.go")
	modifyA := mustPlan(t, "t1", []WorkspacePath{a}, nil)
	createA := mustPlan(t, "t2", nil, []WorkspacePath{a})
	other := mustPlan(t, "t3", []WorkspacePath{b}, []WorkspacePath{c})

	if !modifyA.Overlaps(createA) || !createA.Overlaps(modifyA) {
		t.Fatal("modify and create of the same path do not overlap")
	}
	if modifyA.Overlaps(other) || other.Overlaps(createA) {
		t.Fatal("disjoint plans overlap")
	}
}

func TestPlanDependsOnは相手がcreateするパスをmodifyするときだけ真になる(t *testing.T) {
	a, b := mustPath(t, "a.go"), mustPath(t, "b.go")
	creator := mustPlan(t, "t1", nil, []WorkspacePath{a})
	modifier := mustPlan(t, "t2", []WorkspacePath{a}, nil)
	unrelated := mustPlan(t, "t3", []WorkspacePath{b}, nil)

	if !modifier.DependsOn(creator) {
		t.Fatal("modifier of a created path does not depend on its creator")
	}
	if creator.DependsOn(modifier) || unrelated.DependsOn(creator) {
		t.Fatal("unexpected dependency")
	}
}

func mustPlan(t *testing.T, ticketID string, modify []WorkspacePath, create []WorkspacePath) Plan {
	t.Helper()
	plan, err := NewPlan(ticketID, modify, create)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}
