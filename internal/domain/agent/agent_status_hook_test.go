package agent

import (
	"reflect"
	"testing"
)

func TestAgentStatusHooksは作業開始でpendingと応答後にreadyのコマンドをこの順で返す(t *testing.T) {
	got := AgentStatusHooks()

	want := []AgentStatusHook{
		NewAgentStatusHook(TurnStarted, "paracell pending"),
		NewAgentStatusHook(TurnFinished, "paracell ready"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("hooks = %#v, want %#v", got, want)
	}
}

func TestAgentStatusHooksの戻り値を書き換えても次の呼び出しに影響しない(t *testing.T) {
	first := AgentStatusHooks()
	first[0] = NewAgentStatusHook(TurnFinished, "paracell ready")

	second := AgentStatusHooks()

	if second[0].Trigger() != TurnStarted || second[0].Command() != "paracell pending" {
		t.Fatalf("hooks[0] = %#v, want turn-started/paracell pending", second[0])
	}
}

func TestAgentAllowedCommandsはreviewとimplementを返す(t *testing.T) {
	got := AgentAllowedCommands()

	if want := []string{"paracell review", "paracell implement"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("commands = %v, want %v", got, want)
	}
}

func TestAgentTriggerは作業の開始と終了を受け付ける(t *testing.T) {
	for _, value := range []string{"turn-started", "turn-finished"} {
		got, err := NewAgentTrigger(value)
		if err != nil {
			t.Fatalf("NewAgentTrigger(%q)でエラーが返った: %v", value, err)
		}
		if string(got) != value {
			t.Fatalf("trigger = %q, want %q", got, value)
		}
	}
}

func TestAgentTriggerは空文字と未知の値をエラーにする(t *testing.T) {
	for _, value := range []string{"", "UserPromptSubmit", "turn-start"} {
		if _, err := NewAgentTrigger(value); err == nil {
			t.Fatalf("NewAgentTrigger(%q)でエラーが返らなかった", value)
		}
	}
}
