package output

import "fmt"

func FormatStartResult(issue string, started bool) string {
	if started {
		return fmt.Sprintf("started %s\n", issue)
	}
	return fmt.Sprintf("already started %s\n", issue)
}
