package plan

import "fmt"

type Plan struct {
	TicketID string
	Modify   []WorkspacePath
	Create   []WorkspacePath
	Sequence uint64
}

func NewPlan(ticketID string, modify []WorkspacePath, create []WorkspacePath) (Plan, error) {
	if ticketID == "" {
		return Plan{}, fmt.Errorf("plan ticket id is required")
	}
	plan := Plan{TicketID: ticketID, Modify: uniquePaths(modify), Create: uniquePaths(create)}
	if len(plan.Modify) == 0 && len(plan.Create) == 0 {
		return Plan{}, fmt.Errorf("plan requires at least one modify or create path")
	}
	modified := NewExistingPaths(plan.Modify)
	for _, p := range plan.Create {
		if modified.Contains(p) {
			return Plan{}, fmt.Errorf("path %q is declared as both modify and create", p.Value)
		}
	}
	return plan, nil
}

func (p Plan) Paths() []WorkspacePath {
	return append(append([]WorkspacePath(nil), p.Modify...), p.Create...)
}

func (p Plan) Overlaps(other Plan) bool {
	paths := NewExistingPaths(p.Paths())
	for _, path := range other.Paths() {
		if paths.Contains(path) {
			return true
		}
	}
	return false
}

func (p Plan) DependsOn(other Plan) bool {
	created := NewExistingPaths(other.Create)
	for _, path := range p.Modify {
		if created.Contains(path) {
			return true
		}
	}
	return false
}

func uniquePaths(paths []WorkspacePath) []WorkspacePath {
	seen := make(map[WorkspacePath]struct{}, len(paths))
	var unique []WorkspacePath
	for _, p := range paths {
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		unique = append(unique, p)
	}
	return unique
}
