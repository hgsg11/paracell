package app

import (
	"errors"
	"testing"

	"github.com/hgsg11/paracell/internal/adapter/output"
	"github.com/hgsg11/paracell/internal/usecase"
)

func TestSyncResultは片付けたCellと片付けに失敗したCellを出力に渡す(t *testing.T) {
	result := usecase.SyncCellsOutput{
		Cleaned:     []string{"175"},
		CleanFailed: []usecase.CellCleanFailure{{Cell: "172", Err: errors.New("remove worktree")}},
	}

	got := output.FormatSyncResult(syncResult(result))

	want := "cleaned 175\nclean failed 172: remove worktree\n"
	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}
