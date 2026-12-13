package port

import "testing"

func TestPullRequestState_AC2_NewPullRequestStateはghの状態だけを受け付ける(t *testing.T) {
	for _, value := range []string{"OPEN", "MERGED", "CLOSED"} {
		if got, err := NewPullRequestState(value); err != nil || string(got) != value {
			t.Errorf("NewPullRequestState(%q) = %q, %v", value, got, err)
		}
	}

	_, err := NewPullRequestState("DRAFT")

	if err == nil {
		t.Fatal("NewPullRequestState accepted DRAFT")
	}
}

func TestStartResult_AC2_NewStartResultは既知の結果だけを受け付ける(t *testing.T) {
	for _, result := range []StartResult{StartResultStarted, StartResultWaiting, StartResultAlreadyStarted} {
		if got, err := NewStartResult(string(result)); err != nil || got != result {
			t.Errorf("NewStartResult(%q) = %q, %v", result, got, err)
		}
	}

	_, err := NewStartResult("blocked")

	if err == nil {
		t.Fatal("NewStartResult accepted an unknown result")
	}
}

func TestQueueResult_AC2_NewQueueResultは既知の結果だけを受け付ける(t *testing.T) {
	for _, result := range []QueueResult{QueueResultQueued, QueueResultRejected, QueueResultDeferred} {
		if got, err := NewQueueResult(string(result)); err != nil || got != result {
			t.Errorf("NewQueueResult(%q) = %q, %v", result, got, err)
		}
	}

	_, err := NewQueueResult("waiting")

	if err == nil {
		t.Fatal("NewQueueResult accepted an unknown result")
	}
}
