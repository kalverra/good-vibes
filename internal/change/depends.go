package change

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// Dependencies resolves depends_on lists against the main tree.
type Dependencies struct {
	store        *Store // the main tree's changes
	decisionsDir string // where `done` writes ADRs; "" when no decision type is set
}

// Dependency is one resolved depends_on entry.
type Dependency struct {
	Slug   string
	Status Status // the active change's status; "" when closed or missing
	Closed bool   // its ADR exists in decisionsDir
}

// Met reports whether the dependency is finished. A closed change is met, and
// so is an active change at done that `done` has not removed yet.
func (d Dependency) Met() bool {
	return d.Closed || d.Status == StatusDone
}

// Missing reports whether neither an active change nor an ADR exists.
func (d Dependency) Missing() bool {
	return !d.Closed && d.Status == ""
}

// State names the dependency's state for a person: its status, done for a
// closed change, or not found when neither exists.
func (d Dependency) State() string {
	switch {
	case d.Missing():
		return "not found"
	case d.Closed:
		return string(StatusDone)
	default:
		return string(d.Status)
	}
}

// NewDependencies returns a resolver for a main-tree change store and its
// decisions folder. An empty decisionsDir means no decision doc type is set.
func NewDependencies(store *Store, decisionsDir string) Dependencies {
	return Dependencies{store: store, decisionsDir: decisionsDir}
}

// Resolve returns each depends_on entry in list order.
func (d Dependencies) Resolve(meta Meta) ([]Dependency, error) {
	deps := make([]Dependency, 0, len(meta.DependsOn))
	for _, slug := range meta.DependsOn {
		dep, _, err := d.resolve(slug)
		if err != nil {
			return nil, err
		}
		deps = append(deps, dep)
	}
	return deps, nil
}

// Unmet resolves the list and keeps the dependencies that are not finished.
func (d Dependencies) Unmet(meta Meta) ([]Dependency, error) {
	deps, err := d.Resolve(meta)
	if err != nil {
		return nil, err
	}
	unmet := make([]Dependency, 0, len(deps))
	for _, dep := range deps {
		if !dep.Met() {
			unmet = append(unmet, dep)
		}
	}
	return unmet, nil
}

// Problems returns plain messages for every broken depends_on entry. An unmet
// but valid dependency is normal waiting, not a problem.
func (d Dependencies) Problems(slug string, meta Meta) ([]string, error) {
	var problems []string
	seen := make(map[string]bool, len(meta.DependsOn))
	for _, dep := range meta.DependsOn {
		if err := ValidateSlug(dep); err != nil {
			problems = append(problems, fmt.Sprintf("depends_on entry %q is not a valid change slug", dep))
			continue
		}
		if seen[dep] {
			problems = append(problems, fmt.Sprintf("depends_on lists %q twice", dep))
			continue
		}
		seen[dep] = true
		if dep == slug {
			problems = append(problems, fmt.Sprintf("change %q depends on itself", slug))
			continue
		}
		state, _, err := d.resolve(dep)
		if err != nil {
			return nil, err
		}
		switch {
		case state.Missing():
			problems = append(problems, fmt.Sprintf("depends_on names missing change %q", dep))
		case state.Status == StatusRejected:
			problems = append(problems, fmt.Sprintf("change %q depends on rejected change %q", slug, dep))
		}
	}
	cycle, err := d.cycle(slug, meta)
	if err != nil {
		return nil, err
	}
	if cycle != "" {
		problems = append(problems, "dependency cycle: "+cycle)
	}
	return problems, nil
}

// ReplacesProblems returns plain messages for every broken replaces entry. An
// entry names a closed change, so its ADR must exist in the decisions folder.
func (d Dependencies) ReplacesProblems(slug string, meta Meta) ([]string, error) {
	var problems []string
	seen := make(map[string]bool, len(meta.Replaces))
	for _, replaced := range meta.Replaces {
		if err := ValidateSlug(replaced); err != nil {
			problems = append(problems, fmt.Sprintf("replaces entry %q is not a valid change slug", replaced))
			continue
		}
		if seen[replaced] {
			problems = append(problems, fmt.Sprintf("replaces lists %q twice", replaced))
			continue
		}
		seen[replaced] = true
		if replaced == slug {
			problems = append(problems, fmt.Sprintf("change %q replaces itself", slug))
			continue
		}
		if d.decisionsDir == "" {
			problems = append(
				problems,
				fmt.Sprintf("replaces names %q, but no decisions folder is configured", replaced),
			)
			continue
		}
		_, err := os.Stat(ADRPath(d.decisionsDir, replaced))
		switch {
		case err == nil:
		case errors.Is(err, fs.ErrNotExist):
			problems = append(
				problems,
				fmt.Sprintf("replaces names %q, which has no ADR in the decisions folder", replaced),
			)
		default:
			return nil, fmt.Errorf("stat ADR for %q: %w", replaced, err)
		}
	}
	return problems, nil
}

// resolve finds one slug in the active changes first, then in the decisions
// folder. An active folder wins over a stale ADR, so a reused slug takes its
// status from the open change. The second result reports an active folder.
func (d Dependencies) resolve(slug string) (Dependency, bool, error) {
	dep := Dependency{Slug: slug}
	if !validSlug(slug) {
		// Problems reports the invalid slug; resolution treats it as missing.
		return dep, false, nil
	}
	if d.store != nil {
		dir := d.store.Dir(slug)
		info, err := os.Stat(dir)
		switch {
		case err == nil && info.IsDir():
			proposal, err := (&Change{Slug: slug, Dir: dir}).LoadProposal()
			if err != nil {
				return Dependency{}, false, err
			}
			dep.Status = proposal.Meta.Status
			return dep, true, nil
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return Dependency{}, false, fmt.Errorf("stat %s: %w", dir, err)
		}
	}
	if d.decisionsDir != "" {
		path := ADRPath(d.decisionsDir, slug)
		_, err := os.Stat(path)
		switch {
		case err == nil:
			dep.Closed = true
		case !errors.Is(err, fs.ErrNotExist):
			return Dependency{}, false, fmt.Errorf("stat %s: %w", path, err)
		}
	}
	return dep, false, nil
}

// cycle returns a "a -> b -> a" path through active, unfinished changes
// reachable from slug, or "" when there is none. A closed or done change
// cannot hold an open change back, so the walk stops there.
func (d Dependencies) cycle(slug string, meta Meta) (string, error) {
	const (
		visiting = 1
		visited  = 2
	)
	state := make(map[string]int)
	var stack []string
	found := ""

	var visit func(node string, depends []string) error
	visit = func(node string, depends []string) error {
		state[node] = visiting
		stack = append(stack, node)
		defer func() {
			state[node] = visited
			stack = stack[:len(stack)-1]
		}()
		for _, dep := range depends {
			if err := ValidateSlug(dep); err != nil || dep == node {
				continue
			}
			depState, active, err := d.resolve(dep)
			if err != nil {
				return err
			}
			if !active || depState.Met() {
				continue
			}
			switch state[dep] {
			case visiting:
				start := indexOf(stack, dep)
				if start < 0 {
					continue
				}
				path := append(append([]string{}, stack[start:]...), dep)
				found = strings.Join(path, " -> ")
				return nil
			case visited:
				continue
			default:
				proposal, err := (&Change{Slug: dep, Dir: d.store.Dir(dep)}).LoadProposal()
				if err != nil {
					return err
				}
				if err := visit(dep, proposal.Meta.DependsOn); err != nil {
					return err
				}
			}
			if found != "" {
				return nil
			}
		}
		return nil
	}

	if err := visit(slug, meta.DependsOn); err != nil {
		return "", err
	}
	return found, nil
}

// validSlug reports whether slug passes ValidateSlug.
func validSlug(slug string) bool {
	return ValidateSlug(slug) == nil
}

// indexOf returns the position of value in values, or -1.
func indexOf(values []string, value string) int {
	for i, candidate := range values {
		if candidate == value {
			return i
		}
	}
	return -1
}
