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
		item, err := NewPlan(stored.TicketID, stored.Modify, stored.Create)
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
