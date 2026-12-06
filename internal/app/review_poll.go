package app

import (
	"context"
	"time"
)

const reviewPollInterval = 45 * time.Second

func sleepBetweenReviewPolls(ctx context.Context) error {
	timer := time.NewTimer(reviewPollInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
