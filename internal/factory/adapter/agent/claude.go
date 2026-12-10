package agent

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hgsg11/paracell/internal/factory/adapter/command"
	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"github.com/hgsg11/paracell/internal/factory/port"
)

const resultPrefix = "RESULT:"

type Runner interface {
	Output(ctx context.Context, command command.Command) (string, error)
}

type ClaudeAdapter struct {
	Runner Runner
	Root   string
}

var _ port.AgentPort = ClaudeAdapter{}

func (a ClaudeAdapter) QueueTicket(ctx context.Context, issue string) (ticket.QueueReport, error) {
	prompt := fmt.Sprintf("Queue the approved development ticket %s with the paracell-queue skill.", issue)
	output, err := a.Runner.Output(ctx, command.Command{Dir: a.Root, Name: "claude", Args: []string{"-p", prompt, "--allowedTools", queueAllowedTools(a.Root)}, UnsetEnv: []string{"PARACELL_CELL"}})
	if err != nil {
		return ticket.QueueReport{}, fmt.Errorf("queue agent for issue %s: %w", issue, err)
	}
	message, value, found := splitResultLine(output)
	if !found {
		return ticket.QueueReport{}, fmt.Errorf("queue agent for issue %s ended without a %q line", issue, resultPrefix)
	}
	result, err := ticket.NewQueueResult(value)
	if err != nil {
		return ticket.QueueReport{}, fmt.Errorf("queue agent for issue %s: %w", issue, err)
	}
	return ticket.QueueReport{Result: result, Message: message}, nil
}

func splitResultLine(output string) (string, string, bool) {
	trimmed := strings.TrimSpace(output)
	cut := strings.LastIndex(trimmed, "\n")
	last := strings.TrimSpace(trimmed[cut+1:])
	value, found := strings.CutPrefix(last, resultPrefix)
	if !found {
		return "", "", false
	}
	return strings.TrimSpace(trimmed[:max(cut, 0)]), strings.TrimSpace(value), true
}

func queueAllowedTools(root string) string {
	plans := "/" + filepath.Join(root, ".paracell", "plans") + "/**"
	return strings.Join([]string{
		"Skill", "Read", "Grep", "Glob",
		"Write(" + plans + ")", "Edit(" + plans + ")",
		"Bash(printenv PARACELL_CELL)", "Bash(printenv PARACELL_ROOT)",
		"Bash(gh issue view:*)", "Bash(gh issue comment:*)",
		"Bash(paracell planned:*)", "Bash(paracell queue:*)", "Bash(paracell ls:*)",
	}, " ")
}

func (a ClaudeAdapter) Implement(ctx context.Context, request port.ImplementRequest) error {
	prompt := fmt.Sprintf("Implement development ticket %s as the single source of truth using the paracell-implement skill, "+
		"verify its acceptance criteria, commit, push, and create a PR referencing it with the provider's supported syntax. "+
		"Start every comment you post on GitHub with %s.", request.Issue, ticket.AgentMarker)
	session := []string{"--session-id", request.SessionID}
	if request.Attempt > 1 {
		session = []string{"--resume", request.SessionID}
	}
	args := append(append([]string{"-p", prompt}, session...), modelArgs(request.Model)...)
	if _, err := a.Runner.Output(ctx, command.Command{Dir: request.Workdir, Name: "claude", Args: args}); err != nil {
		return fmt.Errorf("implementation agent for issue %s: %w", request.Issue, err)
	}
	return nil
}

func (a ClaudeAdapter) Resume(ctx context.Context, request port.ResumeRequest) error {
	args := append([]string{"-p", resumePrompt(request), "--resume", request.SessionID}, modelArgs(request.Model)...)
	if _, err := a.Runner.Output(ctx, command.Command{Dir: request.Workdir, Name: "claude", Args: args}); err != nil {
		return fmt.Errorf("resumed agent for issue %s: %w", request.Issue, err)
	}
	return nil
}

func resumePrompt(request port.ResumeRequest) string {
	var prompt strings.Builder
	fmt.Fprintf(&prompt, "Continue development ticket %s.", request.Issue)
	if len(request.Instructions) > 0 {
		prompt.WriteString("\n\nInstructions from a person:\n")
		for _, instruction := range request.Instructions {
			fmt.Fprintf(&prompt, "- %s\n", instruction)
		}
	}
	if len(request.Feedback) > 0 {
		prompt.WriteString("\n\nNew feedback on your pull request:\n")
		for _, item := range request.Feedback {
			fmt.Fprintf(&prompt, "- %s: %s\n", item.Author, item.Body)
		}
	}
	fmt.Fprintf(&prompt, "\nAddress them, verify, commit, and push to the pull request. Start every comment you post on GitHub with %s.", ticket.AgentMarker)
	return prompt.String()
}

func modelArgs(model string) []string {
	if model == "" {
		return nil
	}
	return []string{"--model", model}
}
