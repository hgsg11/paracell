package cell

import (
	"errors"
	"testing"
)

func TestCellCreationIsReady_AC6_作成が終わったときだけ真にする(t *testing.T) {
	created := newTestCellGroup(t, "118")
	creating := newTestCellGroup(t, "118")
	creating.BeginCreation()
	failed := newTestCellGroup(t, "118")
	failed.FailCreation(CreationStageSource, errors.New("worktree failed"))

	if !created.Creation().IsReady() || creating.Creation().IsReady() || failed.Creation().IsReady() {
		t.Fatalf("created = %v, creating = %v, failed = %v", created.Creation().IsReady(), creating.Creation().IsReady(), failed.Creation().IsReady())
	}
}
