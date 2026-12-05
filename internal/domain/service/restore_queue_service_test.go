package service

import (
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/domain/queue"
)

func TestRestoreQueueServiceは保存されたNoteを正規化し不正なNoteを拒否する(t *testing.T) {
	// Arrange
	raw := []queue.RestoredQueueEntry{{ID: "e1", Issue: "1", Create: []string{"a.go"}, Template: "feat", Note: "  API\t実装 ", Sequence: 1}}

	// Act
	q, err := RestoreQueueService(raw)

	// Assert
	if err != nil || q.Entries[0].Request.Note != "API 実装" {
		t.Fatalf("entries = %#v, err = %v", q.Entries, err)
	}
	if raw[0].Note != "  API\t実装 " {
		t.Fatalf("raw changed: %#v", raw)
	}
	raw[0].Note = strings.Repeat("x", 21)
	if _, err := RestoreQueueService(raw); err == nil {
		t.Fatal("long note accepted")
	}
}
