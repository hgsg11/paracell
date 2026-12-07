package cell

import "fmt"

func EnsureCommanderCellUniqueService(groups []CellGroup, issue string, name string) error {
	for _, group := range groups {
		if group.issue == issue {
			return fmt.Errorf("commander cell issue %q already exists", issue)
		}
		if group.Name() == name {
			return fmt.Errorf("commander cell name %q already exists", name)
		}
	}
	return nil
}
