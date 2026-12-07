package orchestrate

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// tempEnvNames are the variables that move tool cache keys. Pinning them to one
// folder lets a worker's command and the gate share a cache entry.
var tempEnvNames = []string{"TMPDIR", "TMP", "TEMP", "GOTMPDIR"}

// gitCeilingEnv stops git repository discovery from climbing out of the run
// temp folder. The folder is a sibling of the worktree, so without a ceiling a
// tool that treats its temp dir as a clean workspace would find the project's
// repository above it.
const gitCeilingEnv = "GIT_CEILING_DIRECTORIES"

// BuildEnvProfile builds the part of a worktree's environment the run pins: the
// binary's PATH, the temp variables pointed at the worktree's sibling temp
// folder, the git ceiling that stops discovery there, then the gate's configured
// pins. Every other variable is inherited from the process that runs the
// command.
func BuildEnvProfile(worktree string, pinned map[string]string) []string {
	profile := make([]string, 0, len(tempEnvNames)+2)
	if path, ok := os.LookupEnv("PATH"); ok {
		profile = append(profile, "PATH="+path)
	}
	temp := gitx.WorktreeTemp(worktree)
	for _, name := range tempEnvNames {
		profile = append(profile, name+"="+temp)
	}
	profile = append(profile, gitCeilingEnv+"="+gitCeilings(temp))
	return applyEnv(profile, mapEnv(pinned))
}

// gitCeilings keeps any ceiling the binary already has and adds the run temp
// folder, so a harness-set ceiling survives and a rebuild of the same profile
// is stable.
func gitCeilings(temp string) string {
	paths := filepath.SplitList(os.Getenv(gitCeilingEnv))
	seen := make(map[string]bool, len(paths)+1)
	ceilings := make([]string, 0, len(paths)+1)
	for _, path := range paths {
		if path != "" && !seen[path] {
			seen[path] = true
			ceilings = append(ceilings, path)
		}
	}
	if !seen[temp] {
		ceilings = append(ceilings, temp)
	}
	return strings.Join(ceilings, string(filepath.ListSeparator))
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

// runCachePlaceholder is replaced in a final verify env value with a folder
// under the run's state directory. The binary knows nothing about Go or any
// other tool: the placeholder is a plain path the same way {key} is for ticket
// fetches.
const runCachePlaceholder = "{run_cache}"

// runCacheFolder is the run state's folder for tool caches a final check fills.
// It lives as long as the run, across attempts and resumes.
const runCacheFolder = "cache"

// finalVerifyEnv expands the {run_cache} placeholder in the final gate's env
// pins and creates the folder. A tool cache rooted there warms across attempts
// and a resume, and goes when the run's state is cleaned up.
func (r *runner) finalVerifyEnv(env map[string]string) map[string]string {
	if len(env) == 0 {
		return nil
	}
	cache := filepath.Join(r.runs.Dir(r.run.ID), runCacheFolder)
	expanded := make(map[string]string, len(env))
	for name, value := range env {
		if strings.Contains(value, runCachePlaceholder) {
			if err := fsx.MkdirAll(cache); err != nil {
				r.report("warning: create the run cache folder: %v", err)
			}
			value = strings.ReplaceAll(value, runCachePlaceholder, cache)
		}
		expanded[name] = value
	}
	return expanded
}

// EnsureEnvProfile returns the saved profile, building one from pinned when the
// run has none, and creates every temp folder the profile names. The lane and
// the CLI both use it, so the folders and the profile never disagree. A saved
// profile wins so a resume and an agent-run command use the same values even
// when the process that starts them differs.
func EnsureEnvProfile(worktree string, saved []string, pinned map[string]string) ([]string, error) {
	profile := saved
	if len(profile) == 0 {
		profile = BuildEnvProfile(worktree, pinned)
	}
	if err := ensureTempDirs(worktree, profile); err != nil {
		return nil, err
	}
	return profile, nil
}

// ensureTempDirs creates the worktree's sibling temp folder and every other
// folder the profile points its temp variables at. A relative value resolves
// from the worktree, which is how a sandbox escape pins a folder the harness
// allows when the sibling is out of reach; a pin that names a missing folder
// would otherwise fail every command that writes temp.
func ensureTempDirs(worktree string, profile []string) error {
	sibling := gitx.WorktreeTemp(worktree)
	if err := fsx.MkdirAll(sibling); err != nil {
		return err
	}
	seen := map[string]bool{sibling: true}
	for _, name := range tempEnvNames {
		value, ok := envValue(profile, name)
		if !ok || value == "" {
			continue
		}
		folder := value
		if !filepath.IsAbs(folder) {
			folder = filepath.Join(worktree, folder)
		}
		if seen[folder] {
			continue
		}
		seen[folder] = true
		if err := fsx.MkdirAll(folder); err != nil {
			return err
		}
	}
	return nil
}

// envValue returns the last value for name, the way a child process reads a
// duplicated entry.
func envValue(env []string, name string) (string, bool) {
	value := ""
	found := false
	for _, entry := range env {
		key, got, ok := strings.Cut(entry, "=")
		if ok && key == name {
			value = got
			found = true
		}
	}
	return value, found
}

// ensureEnv builds and saves this lane's env profile when it has none, and
// creates the temp folders that profile names.
func (l *lane) ensureEnv() error {
	if l.worktree == nil || l.store == nil {
		return nil
	}
	saved := l.store.envProfile()
	profile, err := EnsureEnvProfile(l.worktree.Dir, saved, l.r.opts.Config.Implement.Verify.Env)
	if err != nil {
		return err
	}
	if len(saved) == 0 {
		l.store.setEnvProfile(profile)
	}
	l.envProfile = append([]string(nil), profile...)
	return nil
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
