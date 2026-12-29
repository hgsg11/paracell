package cell

type CellCreation struct {
	status      CreationStatus
	failedStage CreationStage
	lastError   string
}

func NewCellCreation() CellCreation {
	return CellCreation{status: CreationReady}
}

func (c CellCreation) Status() CreationStatus { return c.status }

func (c CellCreation) FailedStage() CreationStage { return c.failedStage }

func (c CellCreation) LastError() string { return c.lastError }

func (c CellCreation) IsReady() bool { return c.status == CreationReady }
