package plan

import "fmt"

type RestoredPlan struct {
	TicketID string
	Modify   []string
	Create   []string
	Sequence uint64
}

type PlansFactory struct{}

func (PlansFactory) Restore(raw []RestoredPlan, version uint64) (Plans, error) {
	plans := NewPlans()
	plans.Version = version
	tickets, sequences := map[string]bool{}, map[uint64]bool{}
	for _, stored := range raw {
		if stored.Sequence == 0 {
			return Plans{}, fmt.Errorf("restore plan of ticket %q: sequence is required", stored.TicketID)
		}
		if tickets[stored.TicketID] || sequences[stored.Sequence] {
			return Plans{}, fmt.Errorf("restore plan of ticket %q: duplicate ticket or sequence", stored.TicketID)
		}
		tickets[stored.TicketID], sequences[stored.Sequence] = true, true
		modify, err := restoreWorkspacePaths(stored.Modify)
		if err != nil {
			return Plans{}, fmt.Errorf("restore plan of ticket %q: %w", stored.TicketID, err)
		}
		create, err := restoreWorkspacePaths(stored.Create)
		if err != nil {
			return Plans{}, fmt.Errorf("restore plan of ticket %q: %w", stored.TicketID, err)
		}
		item, err := NewPlan(stored.TicketID, modify, create)
		if err != nil {
			return Plans{}, fmt.Errorf("restore plan of ticket %q: %w", stored.TicketID, err)
		}
		item.Sequence = stored.Sequence
		plans.Items = append(plans.Items, item)
	}
	if len(plans.Items) > 0 && version == 0 {
		return Plans{}, fmt.Errorf("restore plans: version must be greater than zero")
	}
	sortBySequence(plans.Items)
	return plans, nil
}

func restoreWorkspacePaths(values []string) ([]WorkspacePath, error) {
	paths := make([]WorkspacePath, 0, len(values))
	for _, value := range values {
		p, err := NewWorkspacePath(value)
		if err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, nil
}
