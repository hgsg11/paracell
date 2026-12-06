package cell

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
)

type containerKey struct {
	target    string
	container string
}

type CellResourceLayout struct {
	cellDirectory  string
	sourcePaths    map[string]string
	containerNames map[containerKey]string
	containerRoles map[containerKey]string
}

func (l CellResourceLayout) CellDirectory() string { return l.cellDirectory }

func (l CellResourceLayout) SourceWorktreePath(target string) string {
	return filepath.Join(l.cellDirectory, l.sourcePaths[target])
}

func (l CellResourceLayout) ContainerName(target string, container string) string {
	return l.containerNames[containerKey{target: target, container: container}]
}

func (l CellResourceLayout) ContainerRole(target string, container string) string {
	return l.containerRoles[containerKey{target: target, container: container}]
}

type nameCandidate struct {
	identity  string
	base      string
	qualified string
}

func resolveNameCollisions(candidates []nameCandidate) map[string]string {
	names := make(map[string]string, len(candidates))
	for _, candidate := range candidates {
		names[candidate.identity] = candidate.base
	}
	if hasQualified(candidates) {
		for _, identity := range collidingIdentities(candidates, names) {
			for _, candidate := range candidates {
				if candidate.identity == identity && candidate.qualified != "" {
					names[identity] = candidate.qualified
				}
			}
		}
	}
	for _, identity := range collidingIdentities(candidates, names) {
		names[identity] = names[identity] + "-" + shortHash(identity)
	}
	return names
}

func hasQualified(candidates []nameCandidate) bool {
	for _, candidate := range candidates {
		if candidate.qualified != "" {
			return true
		}
	}
	return false
}

func collidingIdentities(candidates []nameCandidate, names map[string]string) []string {
	counts := make(map[string]int, len(candidates))
	for _, candidate := range candidates {
		counts[strings.ToLower(names[candidate.identity])]++
	}
	var colliding []string
	for _, candidate := range candidates {
		if counts[strings.ToLower(names[candidate.identity])] > 1 {
			colliding = append(colliding, candidate.identity)
		}
	}
	return colliding
}

func shortHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])[:8]
}
