package agent

type AgentStatusHook struct {
	trigger AgentTrigger
	command string
}

func NewAgentStatusHook(trigger AgentTrigger, command string) AgentStatusHook {
	return AgentStatusHook{trigger: trigger, command: command}
}

func (h AgentStatusHook) Trigger() AgentTrigger { return h.trigger }

func (h AgentStatusHook) Command() string { return h.command }

func AgentAllowedCommands() []string {
	return []string{"paracell review", "paracell implement"}
}

func AgentStatusHooks() []AgentStatusHook {
	return []AgentStatusHook{
		NewAgentStatusHook(TurnStarted, "paracell pending"),
		NewAgentStatusHook(TurnFinished, "paracell ready"),
	}
}
