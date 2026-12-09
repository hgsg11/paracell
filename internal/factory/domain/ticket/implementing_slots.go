package ticket

import "fmt"

type ImplementingSlots struct {
	free int
}

func NewImplementingSlots(maxImplementing int, implementing int) (ImplementingSlots, error) {
	if maxImplementing < 1 {
		return ImplementingSlots{}, fmt.Errorf("maxImplementing must be at least 1, got %d", maxImplementing)
	}
	return ImplementingSlots{free: max(maxImplementing-implementing, 0)}, nil
}

func (s ImplementingSlots) HasFree() bool {
	return s.free > 0
}

func (s ImplementingSlots) Take() ImplementingSlots {
	return ImplementingSlots{free: max(s.free-1, 0)}
}
