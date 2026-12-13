package workflow

import (
	"time"

	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
)

type Settings struct {
	Columns             ticket.BoardColumns
	FailureLabel        string
	MaxImplementing     int
	Model               string
	ReviewPollInterval  time.Duration
	FailurePollInterval time.Duration
}

type Workflows struct {
	Settings Settings
}
