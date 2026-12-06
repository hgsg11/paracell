package state

type legacyCellRecord struct {
	CellGroup    *legacyCellGroupRecord   `json:"cellGroup"`
	Commander    legacyCommanderRecord    `json:"commander"`
	Targets      []legacyTargetRecord     `json:"targets"`
	Dependencies []legacyDependencyRecord `json:"dependencies"`
}

type legacyCellGroupRecord struct {
	ID                 string               `json:"id"`
	TicketID           string               `json:"ticketId,omitempty"`
	Issue              string               `json:"issue"`
	Project            string               `json:"project"`
	Template           string               `json:"template"`
	NotificationDriver string               `json:"notificationDriver"`
	SourceDriver       string               `json:"sourceDriver"`
	ContainerDriver    string               `json:"containerDriver"`
	Creation           legacyCreationRecord `json:"creation"`
}

type legacyCreationRecord struct {
	Status      string `json:"status"`
	FailedStage string `json:"failedStage"`
	LastError   string `json:"lastError"`
}

type legacyCommanderRecord struct {
	ID          string                `json:"id"`
	CellGroupID string                `json:"cellGroupId"`
	Workspace   legacyWorkspaceRecord `json:"workspace"`
	Status      string                `json:"status"`
}

type legacyWorkspaceRecord struct {
	Driver  string         `json:"driver"`
	Windows []windowRecord `json:"windows"`
}

type legacyTargetRecord struct {
	ID          string                  `json:"id"`
	CellGroupID string                  `json:"cellGroupId"`
	Name        string                  `json:"name"`
	Source      *sourceRecord           `json:"source"`
	Containers  []legacyContainerRecord `json:"containers"`
}

type legacyContainerRecord struct {
	Network         []string `json:"network"`
	SourceContainer string   `json:"sourceContainer"`
	Mode            string   `json:"mode"`
}

type legacyDependencyRecord struct {
	ID          string                `json:"id"`
	CellGroupID string                `json:"cellGroupId"`
	Name        string                `json:"name"`
	Container   legacyContainerRecord `json:"container"`
}
