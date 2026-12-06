package queue

import "fmt"

type ForkRequest struct {
	Template string
	Prefix   string
	Command  string
}

func NewForkRequest(template, prefix, command string) (ForkRequest, error) {
	if template == "" {
		return ForkRequest{}, fmt.Errorf("fork request template is required")
	}
	return ForkRequest{Template: template, Prefix: prefix, Command: command}, nil
}
