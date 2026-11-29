package state

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/hgsg11/paracell/internal/domain/review"
)

// reviewSchema stores one row per Review and one row per pull request of it.
// A Review row exists only while its Cell is in review.
var reviewSchema = []string{
	`CREATE TABLE IF NOT EXISTS reviews (
		id TEXT PRIMARY KEY,
		cell_group_id TEXT NOT NULL UNIQUE,
		handled_until TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS review_pull_requests (
		review_id TEXT NOT NULL REFERENCES reviews(id) ON DELETE CASCADE,
		position INTEGER NOT NULL,
		target_cell_id TEXT NOT NULL,
		number TEXT NOT NULL,
		PRIMARY KEY (review_id, position),
		UNIQUE (review_id, target_cell_id)
	)`,
}

// storedReview is one reviews row with its pull request rows, before the
// domain validates it.
type storedReview struct {
	ID           string
	CellGroupID  string
	HandledUntil string
	PullRequests []review.RestoredPullRequestRef
}

// queryReviews reads every Review row with its pull requests in position order.
func queryReviews(ctx context.Context, queryer stateQueryer) ([]storedReview, error) {
	rows, err := queryer.QueryContext(ctx, "SELECT id, cell_group_id, handled_until FROM reviews ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("query reviews: %w", err)
	}
	var stored []storedReview
	index := map[string]int{}
	for rows.Next() {
		var row storedReview
		if err := rows.Scan(&row.ID, &row.CellGroupID, &row.HandledUntil); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan review: %w", err)
		}
		index[row.ID] = len(stored)
		stored = append(stored, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate reviews: %w", err)
	}
	rows.Close()
	pullRequests, err := queryer.QueryContext(ctx, "SELECT review_id, target_cell_id, number FROM review_pull_requests ORDER BY review_id, position")
	if err != nil {
		return nil, fmt.Errorf("query review pull requests: %w", err)
	}
	defer pullRequests.Close()
	for pullRequests.Next() {
		var reviewID string
		var ref review.RestoredPullRequestRef
		if err := pullRequests.Scan(&reviewID, &ref.TargetCellID, &ref.Number); err != nil {
			return nil, fmt.Errorf("scan review pull request: %w", err)
		}
		i, ok := index[reviewID]
		if !ok {
			return nil, fmt.Errorf("pull request #%s refers to unknown review %q", ref.Number, reviewID)
		}
		stored[i].PullRequests = append(stored[i].PullRequests, ref)
	}
	if err := pullRequests.Err(); err != nil {
		return nil, fmt.Errorf("iterate review pull requests: %w", err)
	}
	return stored, nil
}

// loadReviews restores every persisted Review.
func loadReviews(ctx context.Context, queryer stateQueryer) ([]review.Review, error) {
	stored, err := queryReviews(ctx, queryer)
	if err != nil {
		return nil, err
	}
	reviews := make([]review.Review, 0, len(stored))
	for _, row := range stored {
		handledUntil, err := time.Parse(time.RFC3339Nano, row.HandledUntil)
		if err != nil {
			return nil, fmt.Errorf("restore review %q: handled time: %w", row.ID, err)
		}
		restored, err := review.ReviewFactory{}.Restore(row.ID, row.CellGroupID, row.PullRequests, handledUntil)
		if err != nil {
			return nil, err
		}
		reviews = append(reviews, restored)
	}
	return reviews, nil
}

// applyReviewChanges deletes the Reviews that are gone, inserts the new ones,
// and updates the handled time of the others. The pull requests of a Review
// never change after it is created.
func applyReviewChanges(ctx context.Context, execer stateExecer, current []review.Review, next []review.Review) error {
	currentByID := make(map[string]review.Review, len(current))
	for _, r := range current {
		currentByID[r.ID] = r
	}
	nextByID := make(map[string]struct{}, len(next))
	for _, r := range next {
		nextByID[r.ID] = struct{}{}
	}
	for _, r := range current {
		if _, exists := nextByID[r.ID]; exists {
			continue
		}
		if _, err := execer.ExecContext(ctx, "DELETE FROM reviews WHERE id = ?", r.ID); err != nil {
			return fmt.Errorf("delete review %q: %w", r.ID, err)
		}
	}
	for _, r := range next {
		stored, exists := currentByID[r.ID]
		if !exists {
			if err := insertReview(ctx, execer, r); err != nil {
				return err
			}
			continue
		}
		if stored.CellGroupID != r.CellGroupID || !reflect.DeepEqual(stored.PullRequests, r.PullRequests) {
			return fmt.Errorf("review %q cannot change its Cell or pull requests", r.ID)
		}
		if stored.HandledUntil.Equal(r.HandledUntil) {
			continue
		}
		if _, err := execer.ExecContext(ctx, "UPDATE reviews SET handled_until = ? WHERE id = ?", formatHandledUntil(r.HandledUntil), r.ID); err != nil {
			return fmt.Errorf("update review %q: %w", r.ID, err)
		}
	}
	return nil
}

func insertReview(ctx context.Context, execer stateExecer, r review.Review) error {
	if _, err := execer.ExecContext(ctx, "INSERT INTO reviews (id, cell_group_id, handled_until) VALUES (?, ?, ?)",
		r.ID, r.CellGroupID, formatHandledUntil(r.HandledUntil)); err != nil {
		return fmt.Errorf("insert review %q: %w", r.ID, err)
	}
	for position, pullRequest := range r.PullRequests {
		if _, err := execer.ExecContext(ctx, "INSERT INTO review_pull_requests (review_id, position, target_cell_id, number) VALUES (?, ?, ?, ?)",
			r.ID, position, pullRequest.TargetCellID, pullRequest.Number); err != nil {
			return fmt.Errorf("insert review %q pull request #%s: %w", r.ID, pullRequest.Number, err)
		}
	}
	return nil
}

func formatHandledUntil(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

// cloneReviews copies the Reviews and their pull request lists so that the
// update callback cannot change the loaded ones.
func cloneReviews(reviews []review.Review) []review.Review {
	cloned := make([]review.Review, 0, len(reviews))
	for _, rev := range reviews {
		rev.PullRequests = append([]review.PullRequestRef(nil), rev.PullRequests...)
		cloned = append(cloned, rev)
	}
	return cloned
}

// pullRequestNumbersByGroup reads the pull request numbers of every Review by
// CellGroup ID, without restoring the Reviews.
func pullRequestNumbersByGroup(ctx context.Context, queryer stateQueryer) (map[string][]string, error) {
	stored, err := queryReviews(ctx, queryer)
	if err != nil {
		return nil, err
	}
	numbers := make(map[string][]string, len(stored))
	for _, r := range stored {
		for _, pullRequest := range r.PullRequests {
			numbers[r.CellGroupID] = append(numbers[r.CellGroupID], pullRequest.Number)
		}
	}
	return numbers, nil
}
