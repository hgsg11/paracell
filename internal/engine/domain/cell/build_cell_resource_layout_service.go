package cell

import "sort"

func BuildCellResourceLayoutService(group CellGroup, targets []TargetCell) CellResourceLayout {
	sorted := append([]TargetCell(nil), targets...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].name < sorted[j].name })

	layout := CellResourceLayout{
		cellDirectory:  group.CellDirectory(),
		sourcePaths:    make(map[string]string, len(sorted)),
		containerNames: make(map[containerKey]string),
		containerRoles: make(map[containerKey]string),
	}
	for _, target := range sorted {
		if target.source != nil {
			layout.sourcePaths[target.name] = target.source.path
		}
	}

	targetCandidates := make([]nameCandidate, 0, len(sorted))
	for _, target := range sorted {
		targetCandidates = append(targetCandidates, nameCandidate{identity: target.name, base: SafeResourceName(target.name, "target")})
	}
	targetSegments := resolveNameCollisions(targetCandidates)

	var nameCandidates, roleCandidates []nameCandidate
	keys := make(map[string]containerKey)
	for _, target := range sorted {
		for _, container := range target.containers {
			key := containerKey{target: target.name, container: container.sourceContainer}
			identity := target.name + "/" + container.sourceContainer
			keys[identity] = key
			role := SafeResourceName(container.sourceContainer, "service")
			nameCandidates = append(nameCandidates, nameCandidate{
				identity: identity,
				base:     group.ResourcePrefix() + "-" + targetSegments[target.name] + "-" + SafeResourceName(container.sourceContainer, "container"),
			})
			roleCandidates = append(roleCandidates, nameCandidate{
				identity:  identity,
				base:      role,
				qualified: role + "." + targetSegments[target.name],
			})
		}
	}
	for identity, name := range resolveNameCollisions(nameCandidates) {
		layout.containerNames[keys[identity]] = name
	}
	for identity, role := range resolveNameCollisions(roleCandidates) {
		layout.containerRoles[keys[identity]] = role
	}
	return layout
}
