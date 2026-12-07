package queue

import (
	"errors"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain"
)

func TestNewQueueEntryはチケットとフォーク設定を持つ未保存のentryを作る(t *testing.T) {
	request, err := NewForkRequest("feat", "fix", "codex")
	if err != nil {
		t.Fatal(err)
	}

	entry, err := NewQueueEntry("e1", "t1", request)

	if err != nil || entry != (QueueEntry{ID: "e1", TicketID: "t1", Request: ForkRequest{Template: "feat", Prefix: "fix", Command: "codex"}}) {
		t.Fatalf("entry = %#v, err = %v", entry, err)
	}
	for _, input := range []struct {
		id, ticketID string
		request      ForkRequest
	}{{"", "t1", request}, {"e1", "", request}} {
		if _, err := NewQueueEntry(input.id, input.ticketID, input.request); err == nil {
			t.Fatalf("NewQueueEntry(%#v) returned no error", input)
		}
	}
	if _, err := NewForkRequest("", "", ""); err == nil {
		t.Fatal("fork request without template accepted")
	}
}

func TestQueueEntryFactoryRestoreは保存値を検証して版つきで戻す(t *testing.T) {
	entry, err := QueueEntryFactory{}.Restore("e1", "t1", "feat", "", "", 2)

	if err != nil || entry.Version != 2 || entry.TicketID != "t1" || entry.Request.Template != "feat" {
		t.Fatalf("entry = %#v, err = %v", entry, err)
	}
	if _, err := (QueueEntryFactory{}).Restore("e1", "t1", "feat", "", "", 0); err == nil {
		t.Fatal("entry without version accepted")
	}
	if _, err := (QueueEntryFactory{}).Restore("e1", "t1", "", "", "", 1); err == nil {
		t.Fatal("entry without template accepted")
	}
}

func TestFindTicketEntryとWithoutTicketEntryはチケットのentryを探して除く(t *testing.T) {
	entries := []QueueEntry{{ID: "e1", TicketID: "t1"}, {ID: "e2", TicketID: "t2"}}

	found, err := FindTicketEntry(entries, "t2")
	_, missing := FindTicketEntry(entries, "t3")
	kept := WithoutTicketEntry(entries, "t1")

	if err != nil || found.ID != "e2" || !errors.Is(missing, domain.ErrNotFound) {
		t.Fatalf("found = %#v, err = %v, missing = %v", found, err, missing)
	}
	if len(kept) != 1 || kept[0].ID != "e2" || len(entries) != 2 {
		t.Fatalf("kept = %#v, entries = %#v", kept, entries)
	}
}
