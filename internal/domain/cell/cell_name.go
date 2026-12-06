package cell

func NewCellName(issue string) string {
	return SafeResourceName(issue, "cell")
}
