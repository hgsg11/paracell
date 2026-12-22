package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/ticket"
)

func TestFindStartedTicketGroupService_AC1_開始済みのチケットのCellGroupを返す(t *testing.T) {
	tickets := []ticket.DevelopmentTicket{{ID: "t1", Issue: "1"}, {ID: "t2", Issue: "2"}}
	groups := []cell.CellGroup{newTicketGroup(t, "g1", "1", "t1"), newTicketGroup(t, "g2", "2", "t2")}

	group, err := FindStartedTicketGroupService(tickets, groups, "2")

	if err != nil {
		t.Fatal(err)
	}
	if group.ID() != "g2" {
		t.Fatalf("group = %q, want g2", group.ID())
	}
}

func TestFindStartedTicketGroupService_AC6_登録のないチケットはNotFoundにする(t *testing.T) {
	groups := []cell.CellGroup{newTicketGroup(t, "g1", "1", "t1")}

	_, err := FindStartedTicketGroupService([]ticket.DevelopmentTicket{{ID: "t1", Issue: "1"}}, groups, "9")

	if !errors.Is(err, domain.ErrNotFound) || !strings.Contains(err.Error(), "issue 9 is not queued") {
		t.Fatalf("err = %v", err)
	}
}

func TestFindStartedTicketGroupService_AC6_開始していないチケットはNotFoundにする(t *testing.T) {
	groups := []cell.CellGroup{newTicketGroup(t, "g1", "1", "t1")}

	_, err := FindStartedTicketGroupService([]ticket.DevelopmentTicket{{ID: "t1", Issue: "1"}, {ID: "t2", Issue: "2"}}, groups, "2")

	if !errors.Is(err, domain.ErrNotFound) || !strings.Contains(err.Error(), "issue 2 is not started") {
		t.Fatalf("err = %v", err)
	}
}

func TestFindStartedTicketGroupService_AC6_作成に失敗したCellは拒否する(t *testing.T) {
	failed := newTicketGroup(t, "g1", "1", "t1")
	failed.FailCreation(cell.CreationStageSource, errors.New("worktree failed"))

	_, err := FindStartedTicketGroupService([]ticket.DevelopmentTicket{{ID: "t1", Issue: "1"}}, []cell.CellGroup{failed}, "1")

	if err == nil || !strings.Contains(err.Error(), "is not ready: its creation is failed") {
		t.Fatalf("err = %v", err)
	}
}
