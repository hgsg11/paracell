package plan

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

var (
	ErrHasDependents = errors.New("later plans modify the files it creates")
	ErrBlocked       = errors.New("earlier plans change the same files")
)

type Plans struct {
	Items   []Plan
	Version uint64
}

func NewPlans() Plans {
	return Plans{}
}

func (p *Plans) Add(plan Plan, existing ExistingPaths) (Plan, error) {
	var sequence uint64
	creators := map[WorkspacePath]string{}
	for _, item := range p.Items {
		if item.TicketID == plan.TicketID {
			return Plan{}, fmt.Errorf("ticket %q already has a plan", plan.TicketID)
		}
		sequence = max(sequence, item.Sequence)
		for _, path := range item.Create {
			creators[path] = item.TicketID
		}
	}
	var violations []string
	for _, path := range plan.Modify {
		if _, created := creators[path]; !existing.Contains(path) && !created {
			violations = append(violations, fmt.Sprintf("modify %q: does not exist on disk and no earlier plan creates it", path.Value))
		}
	}
	for _, path := range plan.Create {
		if existing.Contains(path) {
			violations = append(violations, fmt.Sprintf("create %q: already exists on disk", path.Value))
		}
		if creator, created := creators[path]; created {
			violations = append(violations, fmt.Sprintf("create %q: already declared as create by ticket %s", path.Value, creator))
		}
	}
	if len(violations) > 0 {
		return Plan{}, fmt.Errorf("plan has invalid paths:\n  %s", strings.Join(violations, "\n  "))
	}
	plan.Modify = append([]WorkspacePath(nil), plan.Modify...)
	plan.Create = append([]WorkspacePath(nil), plan.Create...)
	plan.Sequence = sequence + 1
	p.Items = append(append([]Plan(nil), p.Items...), plan)
	return plan, nil
}

func (p Plans) Plan(ticketID string) (Plan, bool) {
	for _, item := range p.Items {
		if item.TicketID == ticketID {
			return item, true
		}
	}
	return Plan{}, false
}

func (p Plans) IsStartable(ticketID string) bool {
	if _, ok := p.Plan(ticketID); !ok {
		return false
	}
	return len(p.Blockers(ticketID)) == 0
}

func (p Plans) Blockers(ticketID string) []Plan {
	target, ok := p.Plan(ticketID)
	if !ok {
		return nil
	}
	var blockers []Plan
	for _, item := range p.Items {
		if item.Sequence < target.Sequence && item.Overlaps(target) {
			blockers = append(blockers, item)
		}
	}
	sortBySequence(blockers)
	return blockers
}

func (p Plans) Dependents(ticketID string) []Plan {
	target, ok := p.Plan(ticketID)
	if !ok {
		return nil
	}
	var dependents []Plan
	for _, item := range p.Items {
		if item.Sequence > target.Sequence && item.DependsOn(target) {
			dependents = append(dependents, item)
		}
	}
	sortBySequence(dependents)
	return dependents
}

func (p *Plans) Withdraw(ticketID string) error {
	if len(p.Dependents(ticketID)) > 0 {
		return fmt.Errorf("plan of ticket %q: %w", ticketID, ErrHasDependents)
	}
	p.remove(ticketID)
	return nil
}

func (p *Plans) Release(ticketID string) {
	p.remove(ticketID)
}

func (p *Plans) remove(ticketID string) {
	kept := make([]Plan, 0, len(p.Items))
	for _, item := range p.Items {
		if item.TicketID != ticketID {
			kept = append(kept, item)
		}
	}
	p.Items = kept
}

func sortBySequence(plans []Plan) {
	sort.SliceStable(plans, func(i, j int) bool { return plans[i].Sequence < plans[j].Sequence })
}
