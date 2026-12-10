package workflow

import "time"

type Settings struct {
	FailedLabel        string
	MaxImplementing    int
	Model              string
	ReviewPollInterval time.Duration
}

type Workflows struct {
	Settings Settings
}
