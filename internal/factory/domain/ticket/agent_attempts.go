package ticket

const agentAttemptLimit = 2

type AgentAttempts struct {
	failures int
}

func (a AgentAttempts) Fail() AgentAttempts {
	return AgentAttempts{failures: a.failures + 1}
}

func (a AgentAttempts) IsExhausted() bool {
	return a.failures >= agentAttemptLimit
}
