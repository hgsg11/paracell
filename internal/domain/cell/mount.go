package cell

type Mount struct {
	targetPath string
	sourcePath string
}

func NewMount(targetPath string, sourcePath string) Mount {
	return Mount{targetPath: targetPath, sourcePath: sourcePath}
}

func (m Mount) TargetPath() string { return m.targetPath }

func (m Mount) SourcePath() string { return m.sourcePath }
