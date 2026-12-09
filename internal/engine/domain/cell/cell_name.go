package cell

import "path/filepath"

func NewCellName(issue string) string {
	return SafeResourceName(issue, "cell")
}

func NewCellDirectory(name string) string {
	return filepath.Join(".paracell", "cells", name)
}
