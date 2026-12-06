package cell

import (
	"path/filepath"
	"sort"
	"strings"
)

func BuildSourceResourcesService(group CellGroup, targets []TargetCell) []SourceResource {
	layout := BuildCellResourceLayoutService(group, targets)
	resources := make([]SourceResource, 0, len(targets))
	seen := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		if target.source == nil {
			continue
		}
		if _, exists := seen[target.source.path]; exists {
			continue
		}
		seen[target.source.path] = struct{}{}
		resources = append(resources, NewSourceResource(target.source.path, layout.SourceWorktreePath(target.name), target.source.base, target.source.branch))
	}
	sort.SliceStable(resources, func(i, j int) bool {
		left, right := pathDepth(resources[i].repositoryPath), pathDepth(resources[j].repositoryPath)
		if left != right {
			return left < right
		}
		return resources[i].repositoryPath < resources[j].repositoryPath
	})
	return resources
}

func pathDepth(path string) int {
	clean := filepath.Clean(path)
	if clean == "." {
		return 0
	}
	return strings.Count(clean, string(filepath.Separator)) + 1
}
