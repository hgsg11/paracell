package cell

type SourceResource struct {
	repositoryPath string
	worktreePath   string
	base           string
	branch         string
}

func NewSourceResource(repositoryPath string, worktreePath string, base string, branch string) SourceResource {
	return SourceResource{repositoryPath: repositoryPath, worktreePath: worktreePath, base: base, branch: branch}
}

func (r SourceResource) RepositoryPath() string { return r.repositoryPath }

func (r SourceResource) WorktreePath() string { return r.worktreePath }

func (r SourceResource) Base() string { return r.base }

func (r SourceResource) Branch() string { return r.branch }
