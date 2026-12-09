package ticket

import "strings"

const AgentMarker = "<!-- paracell-factory -->"

type Feedback struct {
	ID     string
	Author string
	Body   string
}

func (f Feedback) IsFromAgent() bool {
	return strings.Contains(f.Body, AgentMarker)
}
