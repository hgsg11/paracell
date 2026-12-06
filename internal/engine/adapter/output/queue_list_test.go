package output

import (
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/query"
)

func TestFormatWaitingQueueは待ちのエントリだけを出す(t *testing.T) {
	if got := FormatWaitingQueue([]query.QueueView{{Issue: "1", State: query.QueueStateRunning}}); got != "" {
		t.Fatalf("output = %q, want empty", got)
	}
	got := FormatWaitingQueue([]query.QueueView{
		{Issue: "1", State: query.QueueStateRunning},
		{Issue: "2", Title: "title", State: query.QueueStateWaiting, BlockedBy: []string{"1"}},
		{Issue: "3", State: query.QueueStateWaiting, BlockedBy: []string{"1", "2"}},
		{Issue: "4", State: query.QueueStateWaiting},
	})
	want := "WAITING\tTITLE\tBLOCKED_BY\n2\ttitle\t1\n3\t-\t1,2\n4\t-\t-\n"
	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestFormatPlannedPathsはkindとpathとissueとタイトルを出す(t *testing.T) {
	got := FormatPlannedPaths([]query.PlannedPathView{{Kind: "create", Path: "a.go", Issue: "1", Title: "t"}, {Kind: "modify", Path: "b.go", Issue: "2"}})
	want := "KIND\tPATH\tISSUE\tTITLE\ncreate\ta.go\t1\tt\nmodify\tb.go\t2\t-\n"
	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestFormatEnqueueResultはすぐ開始できるか待つ相手を出す(t *testing.T) {
	for _, c := range []struct {
		blockedBy []string
		want      string
	}{
		{nil, "ready 3 (paracell start 3 starts it)\n"},
		{[]string{"1", "2"}, "waiting 3 for 1, 2\n"},
	} {
		if got := FormatEnqueueResult("3", c.blockedBy); got != c.want {
			t.Fatalf("output = %q, want %q", got, c.want)
		}
	}
}

func TestFormatWaitingQueue_AC11_長いタイトルを省略して出す(t *testing.T) {
	got := FormatWaitingQueue([]query.QueueView{{Issue: "2", Title: strings.Repeat("a", 45), State: query.QueueStateWaiting}})

	if want := "2\t" + strings.Repeat("a", 39) + "…\t-\n"; !strings.HasSuffix(got, want) {
		t.Fatalf("output = %q, want suffix %q", got, want)
	}
}

func TestFormatWaitingQueue_AC11_40文字のタイトルはそのまま41文字のタイトルは39文字と省略記号にする(t *testing.T) {
	forty, fortyOne := strings.Repeat("a", 40), strings.Repeat("b", 41)

	got := FormatWaitingQueue([]query.QueueView{
		{Issue: "1", Title: forty, State: query.QueueStateWaiting},
		{Issue: "2", Title: fortyOne, State: query.QueueStateWaiting},
	})

	if want := "\n1\t" + forty + "\t-\n2\t" + strings.Repeat("b", 39) + "…\t-\n"; !strings.HasSuffix(got, want) {
		t.Fatalf("output = %q, want suffix %q", got, want)
	}
}

func TestFormatPlannedPaths_AC11_長いタイトルを省略して出す(t *testing.T) {
	got := FormatPlannedPaths([]query.PlannedPathView{{Kind: "modify", Path: "a.go", Issue: "1", Title: strings.Repeat("a", 45)}})

	if want := "modify\ta.go\t1\t" + strings.Repeat("a", 39) + "…\n"; !strings.HasSuffix(got, want) {
		t.Fatalf("output = %q, want suffix %q", got, want)
	}
}
