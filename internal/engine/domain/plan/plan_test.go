package plan

import (
	"reflect"
	"strings"
	"testing"
)

func TestNewPlanは重複を除き両方にあるパスと空の宣言とチケットなしを拒否する(t *testing.T) {
	a, b, c := mustPath(t, "a.go"), mustPath(t, "b.go"), mustPath(t, "c.go")

	plan, err := NewPlan("t1", []string{"a.go", "b.go", "./a.go"}, []string{"c.go", "c.go"})

	if err != nil {
		t.Fatal(err)
	}
	if plan.TicketID != "t1" || plan.Sequence != 0 || !reflect.DeepEqual(plan.Modify, []WorkspacePath{a, b}) || !reflect.DeepEqual(plan.Create, []WorkspacePath{c}) {
		t.Fatalf("plan = %#v", plan)
	}
	if !reflect.DeepEqual(plan.Paths(), []WorkspacePath{a, b, c}) {
		t.Fatalf("paths = %#v", plan.Paths())
	}
	if _, err := NewPlan("t1", []string{"a.go"}, []string{"a.go"}); err == nil {
		t.Fatal("path in both lists accepted")
	}
	if _, err := NewPlan("t1", nil, nil); err == nil {
		t.Fatal("empty plan accepted")
	}
	if _, err := NewPlan("", []string{"a.go"}, nil); err == nil {
		t.Fatal("plan without ticket accepted")
	}
}

func TestNewPlanはワークスペースのファイルでないパスをすべて報告する(t *testing.T) {
	_, err := NewPlan("t1", []string{"/a.go", "ok.go"}, []string{"../b.go"})

	if err == nil || !strings.Contains(err.Error(), `"/a.go"`) || !strings.Contains(err.Error(), `"../b.go"`) {
		t.Fatalf("error = %v", err)
	}
}

func TestPlanOverlapsは種類に関係なく共通のパスで重なる(t *testing.T) {
	modifyA := mustPlan(t, "t1", []string{"a.go"}, nil)
	createA := mustPlan(t, "t2", nil, []string{"a.go"})
	other := mustPlan(t, "t3", []string{"b.go"}, []string{"c.go"})

	if !modifyA.Overlaps(createA) || !createA.Overlaps(modifyA) {
		t.Fatal("modify and create of the same path do not overlap")
	}
	if modifyA.Overlaps(other) || other.Overlaps(createA) {
		t.Fatal("disjoint plans overlap")
	}
}

func TestPlanDependsOnは相手がcreateするパスをmodifyするときだけ真になる(t *testing.T) {
	creator := mustPlan(t, "t1", nil, []string{"a.go"})
	modifier := mustPlan(t, "t2", []string{"a.go"}, nil)
	unrelated := mustPlan(t, "t3", []string{"b.go"}, nil)

	if !modifier.DependsOn(creator) {
		t.Fatal("modifier of a created path does not depend on its creator")
	}
	if creator.DependsOn(modifier) || unrelated.DependsOn(creator) {
		t.Fatal("unexpected dependency")
	}
}

func mustPlan(t *testing.T, ticketID string, modify []string, create []string) Plan {
	t.Helper()
	plan, err := NewPlan(ticketID, modify, create)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestPlanHasSamePaths_AC2_順序と重複によらずmodifyとcreateのパスが同じときだけ同じとする(t *testing.T) {
	declared := mustPlan(t, "t1", []string{"a.go", "b.go"}, []string{"c.go"})
	reordered := mustPlan(t, "t2", []string{"./b.go", "a.go", "b.go"}, []string{"c.go"})
	moreModify := mustPlan(t, "t2", []string{"a.go", "b.go", "d.go"}, []string{"c.go"})
	otherModify := mustPlan(t, "t2", []string{"a.go", "d.go"}, []string{"c.go"})
	swapped := mustPlan(t, "t2", []string{"a.go", "c.go"}, []string{"b.go"})
	noCreate := mustPlan(t, "t2", []string{"a.go", "b.go"}, nil)

	same := declared.HasSamePaths(reordered)
	different := []bool{declared.HasSamePaths(moreModify), declared.HasSamePaths(otherModify), declared.HasSamePaths(swapped), declared.HasSamePaths(noCreate)}

	if !same {
		t.Fatal("reordered plan is not the same")
	}
	for i, got := range different {
		if got {
			t.Fatalf("different plan %d is the same", i)
		}
	}
}
