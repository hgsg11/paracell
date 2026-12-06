package cell

import "fmt"

type Source struct {
	path   string
	base   string
	branch string
}

func NewSource(path string, base string, branch string) (Source, error) {
	if branch == "" {
		return Source{}, fmt.Errorf("source branch is required")
	}
	return Source{path: path, base: base, branch: branch}, nil
}

func (s Source) Path() string { return s.path }

func (s Source) Base() string { return s.base }

func (s Source) Branch() string { return s.branch }
