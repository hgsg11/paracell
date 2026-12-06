package state

import (
	"encoding/json"
	"fmt"
)

type earlierCellRecord struct {
	Commander struct {
		Version   uint64 `json:"version"`
		CellGroup *struct {
			ID                 string `json:"id"`
			Issue              string `json:"issue"`
			Project            string `json:"project"`
			Template           string `json:"template"`
			NotificationDriver string `json:"notificationDriver"`
			SourceDriver       string `json:"sourceDriver"`
			ContainerDriver    string `json:"containerDriver"`
		} `json:"cellGroup"`
		Creation           legacyCreationRecord `json:"creation"`
		Issue              string               `json:"issue"`
		Project            string               `json:"project"`
		Template           string               `json:"template"`
		SourceDriver       string               `json:"sourceDriver"`
		ContainerDriver    string               `json:"containerDriver"`
		NotificationDriver string               `json:"notificationDriver"`
		Targets            []string             `json:"targets"`
		Dependencies       []string             `json:"dependencies"`
	} `json:"commander"`
	Targets []struct {
		CommanderID string                 `json:"commanderId"`
		Container   *legacyContainerRecord `json:"container"`
	} `json:"targets"`
	Dependencies []struct {
		CommanderID string `json:"commanderId"`
	} `json:"dependencies"`
}

func decodeLegacyCellRecord(data []byte, version uint64) (legacyCellRecord, error) {
	var record legacyCellRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return legacyCellRecord{}, err
	}
	if record.CellGroup != nil {
		return record, nil
	}
	var earlier earlierCellRecord
	if err := json.Unmarshal(data, &earlier); err != nil {
		return legacyCellRecord{}, err
	}
	if earlier.Commander.Version != version {
		return legacyCellRecord{}, fmt.Errorf("CommanderCell %q version %d does not match its state row version %d", record.Commander.ID, earlier.Commander.Version, version)
	}
	for i := range record.Targets {
		if len(record.Targets[i].Containers) == 0 && i < len(earlier.Targets) && earlier.Targets[i].Container != nil {
			record.Targets[i].Containers = []legacyContainerRecord{*earlier.Targets[i].Container}
		}
	}
	old := earlier.Commander
	if old.CellGroup != nil {
		raw := old.CellGroup
		record.CellGroup = &legacyCellGroupRecord{
			ID: raw.ID, Issue: raw.Issue, Project: raw.Project, Template: raw.Template,
			NotificationDriver: raw.NotificationDriver, SourceDriver: raw.SourceDriver, ContainerDriver: raw.ContainerDriver,
			Creation: old.Creation,
		}
		record.Commander.CellGroupID = raw.ID
		return record, nil
	}
	return decodeLegacyRecordWithoutCellGroup(record, earlier)
}

func decodeLegacyRecordWithoutCellGroup(record legacyCellRecord, earlier earlierCellRecord) (legacyCellRecord, error) {
	old := earlier.Commander
	groupID := record.Commander.ID
	record.CellGroup = &legacyCellGroupRecord{
		ID: groupID, Issue: old.Issue, Project: old.Project, Template: old.Template,
		NotificationDriver: old.NotificationDriver, SourceDriver: old.SourceDriver, ContainerDriver: old.ContainerDriver,
		Creation: old.Creation,
	}
	record.Commander.CellGroupID = groupID
	targetIDs := make(map[string]bool, len(old.Targets))
	for _, id := range old.Targets {
		targetIDs[id] = true
	}
	dependencyIDs := make(map[string]bool, len(old.Dependencies))
	for _, id := range old.Dependencies {
		dependencyIDs[id] = true
	}
	for i := range record.Targets {
		target := &record.Targets[i]
		if i >= len(earlier.Targets) || earlier.Targets[i].CommanderID != record.Commander.ID || !targetIDs[target.ID] {
			return legacyCellRecord{}, fmt.Errorf("invalid legacy TargetCell membership %q", target.ID)
		}
		delete(targetIDs, target.ID)
		target.CellGroupID = groupID
	}
	for i := range record.Dependencies {
		dependency := &record.Dependencies[i]
		if i >= len(earlier.Dependencies) || earlier.Dependencies[i].CommanderID != record.Commander.ID || !dependencyIDs[dependency.ID] {
			return legacyCellRecord{}, fmt.Errorf("invalid legacy DependencyCell membership %q", dependency.ID)
		}
		delete(dependencyIDs, dependency.ID)
		dependency.CellGroupID = groupID
	}
	if len(targetIDs) != 0 || len(dependencyIDs) != 0 {
		return legacyCellRecord{}, fmt.Errorf("legacy CommanderCell references missing Cells")
	}
	return record, nil
}
