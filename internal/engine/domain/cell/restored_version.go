package cell

import "fmt"

func requireRestoredVersion(aggregate string, id string, version uint64) error {
	if version == 0 {
		return fmt.Errorf("restore %s %q: version must be greater than zero", aggregate, id)
	}
	return nil
}
