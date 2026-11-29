package queue

import "fmt"

// ForkRequest holds the fork arguments that paracell uses itself when a queued
// entry starts. An empty Prefix means the default prefix and an empty Note means
// no note.
type ForkRequest struct {
	Template string
	Prefix   string
	Command  string
	Note     string
}

// NoteRule normalizes a non-empty note or rejects it. The cell module owns the
// CellGroup note rule, so the Queue takes it as an argument instead of
// importing cell.
type NoteRule func(note string) (string, error)

// NewForkRequest requires a template and normalizes a non-empty note with
// noteRule.
func NewForkRequest(template, prefix, command, note string, noteRule NoteRule) (ForkRequest, error) {
	if template == "" {
		return ForkRequest{}, fmt.Errorf("fork request template is required")
	}
	if note != "" {
		normalized, err := noteRule(note)
		if err != nil {
			return ForkRequest{}, err
		}
		note = normalized
	}
	return ForkRequest{Template: template, Prefix: prefix, Command: command, Note: note}, nil
}
