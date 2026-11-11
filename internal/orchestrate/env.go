package orchestrate

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// RunTempDir is where a run points its temp variables, relative to a worktree.
// It sits inside the tree so a harness sandbox that lets an agent edit code
// also lets it write temp files, and .good-vibes/ is ignored by git, so the
// folder never reaches a checkpoint.
const RunTempDir = ".good-vibes/tmp"

// runTempDir is the folder inside a lane's worktree.
const runTempDir = RunTempDir

// tempEnvNames are the variables that move tool cache keys. Pinning them to one
// folder lets a worker's command and the gate share a cache entry.
var tempEnvNames = []string{"TMPDIR", "TMP", "TEMP", "GOTMPDIR"}

// BuildEnvProfile builds the part of a worktree's environment the run pins: the
// binary's PATH, the temp variables pointed inside the worktree, then the gate's
// configured pins. Every other variable is inherited from the process that runs
// the command.
func BuildEnvProfile(worktree string, pinned map[string]string) []string {
	return buildEnvProfile(worktree, pinned)
}

// buildEnvProfile builds the part of a lane's environment the run pins: the
// binary's PATH, the temp variables pointed inside the lane worktree, then the
// gate's configured pins. Every other variable is inherited from the process
// that runs the command.
func buildEnvProfile(worktree string, pinned map[string]string) []string {
	profile := make([]string, 0, len(tempEnvNames)+1)
	if path, ok := os.LookupEnv("PATH"); ok {
		profile = append(profile, "PATH="+path)
	}
	temp := filepath.Join(worktree, runTempDir)
	for _, name := range tempEnvNames {
		profile = append(profile, name+"="+temp)
	}
	return applyEnv(profile, mapEnv(pinned))
}

// mapEnv renders a map of overrides as sorted KEY=value entries, so a rebuild
// of the same profile is stable in state.json.
func mapEnv(values map[string]string) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	entries := make([]string, 0, len(names))
	for _, name := range names {
		entries = append(entries, name+"="+values[name])
	}
	return entries
}

// applyEnv returns base with every KEY=value in overrides replacing the same
// key in place. A key base does not hold is appended. An override without a
// key is dropped, so a hand-edited state file cannot invent one.
func applyEnv(base, overrides []string) []string {
	env := make([]string, 0, len(base)+len(overrides))
	env = append(env, base...)
	for _, override := range overrides {
		name, _, ok := strings.Cut(override, "=")
		if !ok || name == "" {
			continue
		}
		found := false
		for i, entry := range env {
			key, _, ok := strings.Cut(entry, "=")
			if ok && key == name {
				env[i] = override
				found = true
			}
		}
		if !found {
			env = append(env, override)
		}
	}
	return env
}

// ensureEnv builds and saves this lane's env profile when it has none, and
// creates the temp folder inside its worktree. A saved profile wins so a resume
// and an agent-run command use the same values even when the process that
// starts them differs.
func (l *lane) ensureEnv() error {
	if l.worktree == nil || l.store == nil {
		return nil
	}
	profile := l.store.envProfile()
	if len(profile) == 0 {
		profile = buildEnvProfile(l.worktree.Dir, l.r.opts.Config.Implement.Verify.Env)
		l.store.setEnvProfile(profile)
	}
	l.envProfile = append([]string(nil), profile...)
	return fsx.MkdirAll(filepath.Join(l.worktree.Dir, runTempDir))
}

// CommandEnv is the full environment for a run's commands: the calling
// process's environment with the saved profile and any per-gate pins applied.
func CommandEnv(profile []string, pinned map[string]string) []string {
	return applyEnv(applyEnv(os.Environ(), profile), mapEnv(pinned))
}

// KeyEnv is the pinned part of CommandEnv: the saved profile plus this gate's
// pins. The gate hashes it into a result key, so a changed pin misses while a
// different inherited variable, such as HOME, keeps the pass.
func KeyEnv(profile []string, pinned map[string]string) []string {
	return applyEnv(append([]string(nil), profile...), mapEnv(pinned))
}

// commandEnv is the full environment for this lane's commands: the calling
// process's environment with the saved profile and any per-gate pins applied.
func (l *lane) commandEnv(pinned map[string]string) []string {
	return CommandEnv(l.envProfile, pinned)
}

// keyEnv is the pinned part of commandEnv: the saved profile plus this gate's
// pins. The gate hashes it into a result key, so a changed pin misses while a
// different inherited variable, such as HOME, keeps the pass.
func (l *lane) keyEnv(pinned map[string]string) []string {
	return KeyEnv(l.envProfile, pinned)
}
