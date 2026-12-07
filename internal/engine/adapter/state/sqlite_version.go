package state

import (
	"database/sql"
	"fmt"

	"github.com/hgsg11/paracell/internal/engine/domain"
)

func requireVersionedRow(result sql.Result, operation string, aggregate string, id string, version uint64) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("inspect %s %s %q: %w", operation, aggregate, id, err)
	}
	if affected != 1 {
		return fmt.Errorf("%w: %s %s %q expected version %d", domain.ErrVersionConflict, operation, aggregate, id, version)
	}
	return nil
}
