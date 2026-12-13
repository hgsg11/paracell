package workflow

import "time"

type Settings struct {
	MaxImplementing     int
	Model               string
	ReviewPollInterval  time.Duration
	FailurePollInterval time.Duration
}

type Workflows struct {
	Settings Settings
}
