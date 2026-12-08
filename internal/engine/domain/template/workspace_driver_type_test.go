package template

import (
	"strings"
	"testing"
)

func TestNewWorkspaceDriverType_AC4_設定ではtmuxだけを受け取りheadlessとそれ以外を拒否する(t *testing.T) {
	tmux, tmuxErr := NewWorkspaceDriverType("tmux")
	_, headlessErr := NewWorkspaceDriverType("headless")
	_, otherErr := NewWorkspaceDriverType("screen")

	if tmuxErr != nil || tmux != Tmux {
		t.Fatalf("tmux = %q, err = %v", tmux, tmuxErr)
	}
	if headlessErr == nil || !strings.Contains(headlessErr.Error(), `invalid workspace driver type "headless"`) {
		t.Fatalf("headless error = %v", headlessErr)
	}
	if otherErr == nil || !strings.Contains(otherErr.Error(), `invalid workspace driver type "screen"`) {
		t.Fatalf("other error = %v", otherErr)
	}
}
