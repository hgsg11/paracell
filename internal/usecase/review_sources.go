package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/hgsg11/paracell/internal/domain/cell"
	"github.com/hgsg11/paracell/internal/domain/review"
)

var ErrNoReview = errors.New("cell has no review")

type reviewSource struct {
	TargetCellID string
	TargetName   string
	Resource     cell.SourceResource
}

func reviewSources(group cell.CellGroup, targets []cell.TargetCell) []reviewSource {
	members, _ := cell.SelectCellGroupMembersService(group.ID(), targets, nil)
	var sources []reviewSource
	for _, resource := range cell.BuildSourceResourcesService(group, members) {
		for _, target := range members {
			if source, ok := target.Source(); ok && source.Path() == resource.RepositoryPath() {
				sources = append(sources, reviewSource{TargetCellID: target.ID(), TargetName: target.Name(), Resource: resource})
				break
			}
		}
	}
	return sources
}

type pullRequestSource struct {
	reviewSource
	Number string
}

func pullRequestSources(r review.Review, sources []reviewSource) ([]pullRequestSource, error) {
	paired := make([]pullRequestSource, 0, len(r.PullRequests))
	for _, pullRequest := range r.PullRequests {
		found := false
		for _, source := range sources {
			if source.TargetCellID == pullRequest.TargetCellID {
				paired = append(paired, pullRequestSource{reviewSource: source, Number: pullRequest.Number})
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("pull request #%s refers to target cell %q without a source", pullRequest.Number, pullRequest.TargetCellID)
		}
	}
	return paired, nil
}

func reviewPort(ctx context.Context, config ConfigPort, factory ReviewProviderFactory) (ReviewPort, error) {
	templates, err := config.Load(ctx)
	if err != nil {
		return nil, err
	}
	if !templates.ReviewDriverType.Enabled() {
		return nil, fmt.Errorf("providers.review is not configured: %w", ErrNoReview)
	}
	return factory.Review(templates.ReviewDriverType)
}

func fetchPullRequests(ctx context.Context, port ReviewPort, pullRequests []pullRequestSource) ([]PullRequestReport, error) {
	reports := make([]PullRequestReport, 0, len(pullRequests))
	for _, pullRequest := range pullRequests {
		report, err := port.PullRequest(ctx, pullRequest.Resource, pullRequest.Number)
		if err != nil {
			return nil, fmt.Errorf("pull request #%s: %w", pullRequest.Number, err)
		}
		reports = append(reports, report)
	}
	return reports, nil
}

func pullRequestStatuses(reports []PullRequestReport) []review.PullRequestStatus {
	statuses := make([]review.PullRequestStatus, 0, len(reports))
	for _, report := range reports {
		statuses = append(statuses, report.Status)
	}
	return statuses
}

func mergeOpenPullRequests(ctx context.Context, port ReviewPort, pullRequests []pullRequestSource, reports []PullRequestReport, method MergeMethod) error {
	for i, report := range reports {
		if report.Status.State == review.PullRequestClosed {
			return fmt.Errorf("pull request #%s is closed without a merge; choose paracell merged or paracell abandon", pullRequests[i].Number)
		}
	}
	for i, report := range reports {
		if report.Status.State != review.PullRequestOpen {
			continue
		}
		if err := port.MergePullRequest(ctx, pullRequests[i].Resource, pullRequests[i].Number, method); err != nil {
			return fmt.Errorf("merge pull request #%s: %w", pullRequests[i].Number, err)
		}
	}
	return nil
}
