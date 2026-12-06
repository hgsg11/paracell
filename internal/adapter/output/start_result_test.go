package output

import "testing"

func TestFormatStartResultは開始したか開始済みだったかを出す(t *testing.T) {
	if got := FormatStartResult("176", true); got != "started 176\n" {
		t.Fatalf("started = %q", got)
	}
	if got := FormatStartResult("176", false); got != "already started 176\n" {
		t.Fatalf("already started = %q", got)
	}
}
