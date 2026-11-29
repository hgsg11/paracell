package cell

type CellName struct {
	Value string
}

func NewCellName(issue string) CellName {
	return CellName{Value: SafeResourceName(issue, "cell")}
}

// CellNameOf returns the Value of the CellName the issue maps to. The Queue
// takes it to compare issues by Cell name without importing cell.
func CellNameOf(issue string) string {
	return NewCellName(issue).Value
}
