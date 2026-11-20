package gitx

// GitCalls reports the git processes r has started, so a test can pin a budget
// per operation.
func (r *Repo) GitCalls() int64 {
	return r.calls.Load()
}

// ResetGitCalls zeroes r's process counter, so a test can time one operation.
func (r *Repo) ResetGitCalls() {
	r.calls.Store(0)
}

// StageRepo returns the repo w stages with, so a test can read its budgets.
func (w *Worktree) StageRepo() *Repo {
	return w.localRepo()
}

// SetSSHHostResolver overrides `ssh -G` host resolution for tests.
func (r *Repo) SetSSHHostResolver(fn func(host string) (string, bool)) {
	r.resolveSSHHost = fn
}
