package output

import "testing"

func TestFormatSyncResultは終端にしたCellと判断待ちと開始と失敗を出す(t *testing.T) {
	if got := FormatSyncResult(SyncResult{}); got != "nothing to sync\n" {
		t.Fatalf("output = %q", got)
	}
	got := FormatSyncResult(SyncResult{
		Merged:    []string{"175"},
		Excluded:  []string{"176"},
		Undecided: []string{"174"},
		Held:      []HeldCell{{Cell: "173", Reason: "issue 173 cannot be excluded"}},
		Started:   []string{"177"},
		Failed:    []FailedStart{{Issue: "178", Reason: "create source"}},
	})
	want := "merged 175\nexcluded 176\nundecided 174: PRs are partly merged and partly closed; run paracell merged 174 or paracell abandon 174\nundecided 173: PRs are closed but issue 173 cannot be excluded; a person decides\nstarted 177\nfailed 178: create source\n"
	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

// Sync prints the Cells it cleaned and the ones whose clean failed.
func TestFormatSyncResultは片付けたCellと片付けに失敗したCellを出す(t *testing.T) {
	result := SyncResult{
		Merged:      []string{"175"},
		Cleaned:     []string{"175", "173"},
		CleanFailed: []FailedClean{{Cell: "172", Reason: "remove worktree"}},
		Started:     []string{"177"},
	}

	got := FormatSyncResult(result)

	want := "merged 175\ncleaned 175\ncleaned 173\nclean failed 172: remove worktree\nstarted 177\n"
	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

// The nothing to sync line is printed only when nothing was cleaned either.
func TestFormatSyncResultは片付けだけでもnothing_to_syncを出さない(t *testing.T) {
	for _, tc := range []struct {
		result SyncResult
		want   string
	}{
		{result: SyncResult{Cleaned: []string{"175"}}, want: "cleaned 175\n"},
		{result: SyncResult{CleanFailed: []FailedClean{{Cell: "175", Reason: "remove worktree"}}}, want: "clean failed 175: remove worktree\n"},
	} {
		got := FormatSyncResult(tc.result)

		if got != tc.want {
			t.Fatalf("result %#v: output = %q, want %q", tc.result, got, tc.want)
		}
	}
}
