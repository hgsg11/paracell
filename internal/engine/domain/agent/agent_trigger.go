package agent

import "fmt"

type AgentTrigger string

const (
	TurnStarted  AgentTrigger = "turn-started"
	TurnFinished AgentTrigger = "turn-finished"
)

func NewAgentTrigger(value string) (AgentTrigger, error) {
	trigger := AgentTrigger(value)
	switch trigger {
	case TurnStarted, TurnFinished:
		return trigger, nil
	default:
		return trigger, fmt.Errorf("unsupported agent trigger %q", trigger)
	}
}
