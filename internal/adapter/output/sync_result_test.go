package output

import "testing"

func TestFormatSyncResultは終端にしたCellと判断待ちと開始と失敗を出す(t *testing.T) {
	if got := FormatSyncResult(SyncResult{}); got != "nothing to sync\n" {
		t.Fatalf("output = %q", got)
	}
	got := FormatSyncResult(SyncResult{
		Merged:    []string{"175"},
		Abandoned: []string{"176"},
		Undecided: []string{"174"},
		Started:   []string{"177"},
		Failed:    []FailedStart{{Issue: "178", Reason: "create source"}},
	})
	want := "merged 175\nabandoned 176\nundecided 174: PRs are partly merged and partly closed; run paracell merged 174 or paracell abandon 174\nstarted 177\nfailed 178: create source\n"
	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}
