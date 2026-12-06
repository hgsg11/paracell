package app

import (
	"errors"
	"testing"

	"github.com/hgsg11/paracell/internal/adapter/output"
	"github.com/hgsg11/paracell/internal/domain/ticket"
	"github.com/hgsg11/paracell/internal/usecase"
)

func TestSyncResultは開始したチケットと開始に失敗したチケットを出力に渡す(t *testing.T) {
	result := usecase.SyncCellsOutput{
		Started: []ticket.DevelopmentTicket{{ID: "t1", Issue: "175"}},
		Failed:  []usecase.QueueStartFailure{{Ticket: ticket.DevelopmentTicket{ID: "t2", Issue: "176"}, Err: errors.New("create source")}},
	}

	got := output.FormatSyncResult(syncResult(result))

	want := "started 175\nfailed 176: create source\n"
	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}
