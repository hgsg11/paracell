package output

import "testing"

func TestFormatSyncResult_AC1_開始したチケットと開始に失敗したチケットだけを出す(t *testing.T) {
	result := SyncResult{
		Started: []string{"177"},
		Failed:  []FailedStart{{Issue: "178", Reason: "create source"}},
	}

	got := FormatSyncResult(result)

	if want := "started 177\nfailed 178: create source\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestFormatSyncResultは何もしなかったときにnothing_to_syncを出す(t *testing.T) {
	got := FormatSyncResult(SyncResult{})

	if got != "nothing to sync\n" {
		t.Fatalf("output = %q", got)
	}
}
