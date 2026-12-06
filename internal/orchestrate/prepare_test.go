package orchestrate

import (
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
)

const startProposal = `---
slug: rate-limit-api
status: designed
created: 2026-10-28
---
# Rate limit the API

## Context

Clients hammer the API.

## Decision

Add per-key limits.
`

const startDesign = `# Design: rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] Add the rate_limits table
- [ ] Docs: none (internal only)
`

const startGroupDesign = `# Design: rate limit the API

## Context

Traffic is uneven.

## TODO

### Phase 1: Base first
Parallel: base
- [ ] Add the first base task

### Phase 2: Base second
Parallel: base
- [ ] Add the second base task

### Phase 3: Panel first
Parallel: panel
- [ ] Add the first panel task

### Phase 4: Panel second
Parallel: panel
- [ ] Add the second panel task
`

const startDoneDesign = `# Design: rate limit the API

## TODO

### Phase 1: Storage

- [x] Add the rate_limits table
- [x] Docs: none (internal only)
`

const startRatingTOML = `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
review_cadence = "change"
max_rounds = 2

[implement.pairs.quick]
worker = "claude@quick-worker"
reviewers = ["claude@quick-reviewer"]

[implement.pairs.careful]
worker = "claude@careful-worker"
reviewers = ["claude@careful-reviewer"]

[implement.rating_pairs]
low = "quick"
high = "careful"

[implement.complexity.high]
max_rounds = 5

[implement.risk.low]
review_cadence = "change"

[implement.risk.high]
review_cadence = "phase"

[implement.profiles.careful]
worker = "claude@careful-worker"
reviewers = ["claude@careful-reviewer"]
review_cadence = "phase"
max_rounds = 5

[implement.profiles.quick]
worker = "claude@quick-worker"
reviewers = ["claude@quick-reviewer"]
review_cadence = "change"
max_rounds = 2
`

const startRatingDesign = `# Design

## TODO

### Phase 1: Storage
Complexity: low (simple table)
Risk: low (additive)
- [ ] Add the rate_limits table

### Phase 2: API
Complexity: high (auth middleware)
Risk: high (security boundary)
- [ ] Add the limit middleware

### Phase 3: Docs
- [ ] Docs: update docs/reference/schema.md
`

const startPlainTOML = `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
max_rounds = 2
`

// startMachine is the machine most cases read: every harness is installed and
// no candidate list offers suggestions.
func startMachine() fakeMachine {
	return fakeMachine{harnesses: map[string]PairHarness{
		"claude":   {Installed: true},
		"codex":    {Installed: true},
		"opencode": {Installed: true},
	}}
}

// startConfig loads the embedded defaults plus one TOML layer, with an
// optional explicit profile and flag layer, the way cli loads a start.
func startConfig(t *testing.T, toml, profile string, flags map[string]string) config.Config {
	t.Helper()
	return startLoaded(t, toml, profile, flags).Config
}

// startLoaded reads a project config with its origins, the way cli does.
func startLoaded(t *testing.T, toml, profile string, flags map[string]string) config.Loaded {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, config.ProjectFile), []byte(toml)))
	loaded, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "no-user-config.toml"),
		Flags:          flags,
		Profile:        profile,
	})
	require.NoError(t, err)
	return loaded
}

// startProfiles loads every profile the TOML names, the way cli does when the
// start screen will open.
func startProfiles(t *testing.T, toml string, flags map[string]string) map[string]config.Loaded {
	t.Helper()
	layer, err := config.LoadLayer([]byte(toml), "test")
	require.NoError(t, err)
	names := make([]string, 0, len(layer.Implement.Profiles))
	for name := range layer.Implement.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil
	}
	profiles := make(map[string]config.Loaded, len(names))
	for _, name := range names {
		profiles[name] = startLoaded(t, toml, name, flags)
	}
	return profiles
}

func startChangeStore(t *testing.T, design string) *change.Store {
	t.Helper()
	store := change.NewStore(t.TempDir())
	ch, err := store.Create("rate-limit-api", []byte(startProposal))
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(ch.DesignPath(), []byte(design)))
	return store
}

type startChoiceWant struct {
	style     string
	label     string
	profile   string
	worker    Role
	reviewers []Role
	cadence   string
	maxRounds int
	rosterLen int
	final     *FinalLineup
	teams     int
}

func TestPrepareStart(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		toml         string
		design       string
		profile      string
		flags        map[string]string
		pair         string
		maxRounds    bool
		setsRoles    bool
		allowDone    bool
		loadProfiles bool
		machine      Machine
		wantErr      string

		wantLabels   []string
		wantStyle    string
		wantLabel    string
		wantProfile  string
		wantRoles    Roles
		wantRoster   []PhaseLineup
		wantFinal    *FinalLineup
		wantTeams    int
		wantWarnings []string
		wantRisk     string
		wantChoices  []startChoiceWant
		checkTasks   bool
		wantDone     int
		wantTotal    int
	}{
		{
			// The plain config defines no profiles, so this is also the
			// nil-profiles case: only the single and run choices appear.
			name:   "plain config",
			toml:   startPlainTOML,
			design: startDesign,
			wantLabels: []string{
				"single session",
				"orchestrated",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "orchestrated",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Tier: "mid"},
				Reviewers: []Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &FinalLineup{
				Worker:        Role{Harness: "claude", Tier: "mid"},
				Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
				ReviewersFrom: FinalReviewersFromRun,
				MaxRounds:     2,
			},
			wantTeams: 1,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Tier: "mid"},
					reviewers: []Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Tier: "mid"},
						Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
						ReviewersFrom: FinalReviewersFromRun,
						MaxRounds:     2,
					},
					teams: 1,
				},
			},
		},
		{
			name: "implement.profile set",
			toml: `
[implement]
style = "orchestrated"
profile = "careful"

[implement.profiles.careful]
worker = "claude@careful-worker"
reviewers = ["claude@careful-reviewer"]
review_cadence = "phase"
max_rounds = 5
`,
			design:       startDesign,
			loadProfiles: true,
			wantLabels: []string{
				"single session",
				"orchestrated",
				"careful",
			},
			wantStyle:   StyleOrchestrated,
			wantLabel:   "careful",
			wantProfile: "careful",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Model: "careful-worker"},
				Reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
				Cadence:   config.CadencePhase,
				MaxRounds: 5,
			},
			wantTeams: 1,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
				{
					style:     StyleOrchestrated,
					label:     "careful",
					profile:   "careful",
					worker:    Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
			},
		},
		{
			name:         "--profile flag",
			toml:         startRatingTOML,
			design:       startRatingDesign,
			profile:      "careful",
			loadProfiles: true,
			wantLabels: []string{
				"single session",
				"Pair · careful · config",
				"orchestrated",
				"careful",
				"quick",
			},
			wantStyle:   StyleOrchestrated,
			wantLabel:   "careful",
			wantProfile: "careful",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Model: "careful-worker"},
				Reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
				Cadence:   config.CadencePhase,
				MaxRounds: 5,
			},
			wantTeams: 1,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "Pair · careful · config",
					worker:    Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					rosterLen: 3,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Model: "careful-reviewer"},
						Reviewers:     []Role{{Harness: "claude", Model: "careful-reviewer"}},
						ReviewersFrom: FinalReviewersFromPair,
						MaxRounds:     5,
						WorkerSource:  FinalWorkerSourceSuggested,
						WorkerReason:  "high-rated change",
					},
					teams: 1,
				},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
				{
					style:     StyleOrchestrated,
					label:     "careful",
					profile:   "careful",
					worker:    Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
				{
					style:     StyleOrchestrated,
					label:     "quick",
					profile:   "quick",
					worker:    Role{Harness: "claude", Model: "quick-worker"},
					reviewers: []Role{{Harness: "claude", Model: "quick-reviewer"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Model: "quick-reviewer"},
						Reviewers:     []Role{{Harness: "claude", Model: "quick-reviewer"}},
						ReviewersFrom: FinalReviewersFromRun,
						MaxRounds:     2,
						WorkerSource:  FinalWorkerSourceSuggested,
						WorkerReason:  "high-rated change",
					},
					teams: 1,
				},
			},
		},
		{
			name: "ratings mapped for the change",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
review_cadence = "change"
max_rounds = 2

[implement.pairs.careful]
worker = "claude@careful-worker"
reviewers = ["claude@careful-reviewer"]

[implement.rating_pairs]
high = "careful"

[implement.complexity.high]
max_rounds = 5

[implement.risk.high]
review_cadence = "phase"
`,
			design: `# Design

## TODO

### Phase 1: Storage
Complexity: high (complex migration)
Risk: high (data loss risk)
- [ ] Add the rate_limits table
- [ ] Docs: update docs/reference/schema.md
`,
			wantLabels: []string{
				"single session",
				"Pair · careful · config",
				"orchestrated",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "Pair · careful · config",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Model: "careful-worker"},
				Reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 5,
			},
			wantRoster: []PhaseLineup{{
				Phase:         1,
				PhaseName:     "Phase 1: Storage",
				Worker:        Role{Harness: "claude", Model: "careful-worker"},
				Reviewers:     []Role{{Harness: "claude", Model: "careful-reviewer"}},
				Cadence:       config.CadencePhase,
				CadenceSource: "risk",
			}},
			wantTeams: 1,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "Pair · careful · config",
					worker:    Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadenceChange,
					maxRounds: 5,
					rosterLen: 1,
					teams:     1,
				},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Tier: "mid"},
					reviewers: []Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Tier: "top"},
						Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
						ReviewersFrom: FinalReviewersFromRun,
						MaxRounds:     2,
						WorkerSource:  FinalWorkerSourceSuggested,
						WorkerReason:  "high-rated change",
					},
					teams: 1,
				},
			},
		},
		{
			name: "ratings mapped for some phases",
			toml: `
[implement]
style = "orchestrated"
worker = "claude@quick-worker"
reviewers = ["claude@quick-reviewer"]
review_cadence = "change"
max_rounds = 2

[implement.pairs.quick]
worker = "claude@quick-worker"
reviewers = ["claude@quick-reviewer"]

[implement.pairs.careful]
worker = "claude@careful-worker"
reviewers = ["claude@careful-reviewer"]

[implement.rating_pairs]
low = "quick"
high = "careful"

[implement.complexity.high]
max_rounds = 5

[implement.risk.low]
review_cadence = "change"

[implement.risk.high]
review_cadence = "phase"
`,
			design: startRatingDesign,
			wantLabels: []string{
				"single session",
				"Pair · careful · config",
				"orchestrated",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "Pair · careful · config",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Model: "careful-worker"},
				Reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 5,
			},
			wantRoster: []PhaseLineup{
				{
					Phase:         1,
					PhaseName:     "Phase 1: Storage",
					Worker:        Role{Harness: "claude", Model: "careful-worker"},
					Reviewers:     []Role{{Harness: "claude", Model: "careful-reviewer"}},
					Cadence:       config.CadenceChange,
					CadenceSource: "risk",
				},
				{
					Phase:         2,
					PhaseName:     "Phase 2: API",
					Worker:        Role{Harness: "claude", Model: "careful-worker"},
					Reviewers:     []Role{{Harness: "claude", Model: "careful-reviewer"}},
					Cadence:       config.CadencePhase,
					CadenceSource: "risk",
				},
				{
					Phase:         3,
					PhaseName:     "Phase 3: Docs",
					Worker:        Role{Harness: "claude", Model: "careful-worker"},
					Reviewers:     []Role{{Harness: "claude", Model: "careful-reviewer"}},
					Cadence:       config.CadenceChange,
					CadenceSource: "config",
				},
			},
			wantFinal: &FinalLineup{
				Worker:        Role{Harness: "claude", Model: "careful-reviewer"},
				Reviewers:     []Role{{Harness: "claude", Model: "careful-reviewer"}},
				ReviewersFrom: FinalReviewersFromPair,
				MaxRounds:     5,
				WorkerSource:  FinalWorkerSourceSuggested,
				WorkerReason:  "high-rated change",
			},
			wantTeams: 1,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "Pair · careful · config",
					worker:    Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadenceChange,
					maxRounds: 5,
					rosterLen: 3,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Model: "careful-reviewer"},
						Reviewers:     []Role{{Harness: "claude", Model: "careful-reviewer"}},
						ReviewersFrom: FinalReviewersFromPair,
						MaxRounds:     5,
						WorkerSource:  FinalWorkerSourceSuggested,
						WorkerReason:  "high-rated change",
					},
					teams: 1,
				},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Model: "quick-worker"},
					reviewers: []Role{{Harness: "claude", Model: "quick-reviewer"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Model: "quick-reviewer"},
						Reviewers:     []Role{{Harness: "claude", Model: "quick-reviewer"}},
						ReviewersFrom: FinalReviewersFromRun,
						MaxRounds:     2,
						WorkerSource:  FinalWorkerSourceSuggested,
						WorkerReason:  "high-rated change",
					},
					teams: 1,
				},
			},
		},
		{
			name: "ratings mapped for no phase",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
max_rounds = 2

[implement.complexity.medium]
max_rounds = 5

[implement.profiles.careful]
worker = "claude@careful-worker"
reviewers = ["claude@careful-reviewer"]
review_cadence = "phase"
max_rounds = 5
`,
			design: `# Design

## TODO

### Phase 1: Storage
Complexity: high (complex migration)
Risk: high (data loss risk)
- [ ] Add the rate_limits table
- [ ] Docs: update docs/reference/schema.md
`,
			loadProfiles: true,
			wantLabels: []string{
				"single session",
				"orchestrated",
				"careful",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "orchestrated",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Tier: "mid"},
				Reviewers: []Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &FinalLineup{
				Worker:        Role{Harness: "claude", Tier: "top"},
				Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
				ReviewersFrom: FinalReviewersFromRun,
				MaxRounds:     2,
				WorkerSource:  FinalWorkerSourceSuggested,
				WorkerReason:  "high-rated change",
			},
			wantTeams: 1,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Tier: "mid"},
					reviewers: []Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Tier: "top"},
						Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
						ReviewersFrom: FinalReviewersFromRun,
						MaxRounds:     2,
						WorkerSource:  FinalWorkerSourceSuggested,
						WorkerReason:  "high-rated change",
					},
					teams: 1,
				},
				{
					style:     StyleOrchestrated,
					label:     "careful",
					profile:   "careful",
					worker:    Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
			},
		},
		{
			name:   "worker and reviewer overrides suppress rating roster",
			toml:   startRatingTOML,
			design: startRatingDesign,
			flags: map[string]string{
				"implement.worker":    "claude@override-w",
				"implement.reviewers": `["claude@override-r"]`,
			},
			setsRoles:    true,
			loadProfiles: true,
			wantLabels: []string{
				"single session",
				"orchestrated",
				"careful",
				"quick",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "orchestrated",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Model: "override-w"},
				Reviewers: []Role{{Harness: "claude", Model: "override-r"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &FinalLineup{
				Worker:        Role{Harness: "claude", Model: "override-w"},
				Reviewers:     []Role{{Harness: "claude", Model: "override-r"}},
				ReviewersFrom: FinalReviewersFromRun,
				MaxRounds:     2,
			},
			wantTeams: 1,
			wantRisk:  string(change.LevelHigh),
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Model: "override-w"},
					reviewers: []Role{{Harness: "claude", Model: "override-r"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Model: "override-w"},
						Reviewers:     []Role{{Harness: "claude", Model: "override-r"}},
						ReviewersFrom: FinalReviewersFromRun,
						MaxRounds:     2,
					},
					teams: 1,
				},
				{
					style:     StyleOrchestrated,
					label:     "careful",
					profile:   "careful",
					worker:    Role{Harness: "claude", Model: "override-w"},
					reviewers: []Role{{Harness: "claude", Model: "override-r"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
				{
					style:     StyleOrchestrated,
					label:     "quick",
					profile:   "quick",
					worker:    Role{Harness: "claude", Model: "override-w"},
					reviewers: []Role{{Harness: "claude", Model: "override-r"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Model: "override-w"},
						Reviewers:     []Role{{Harness: "claude", Model: "override-r"}},
						ReviewersFrom: FinalReviewersFromRun,
						MaxRounds:     2,
					},
					teams: 1,
				},
			},
		},
		{
			name:   "no-reviewers",
			toml:   startPlainTOML,
			design: startDesign,
			flags: map[string]string{
				"implement.reviewers":       "[]",
				"implement.final.reviewers": "[]",
			},
			setsRoles: true,
			wantLabels: []string{
				"single session",
				"orchestrated",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "orchestrated",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Tier: "mid"},
				Reviewers: []Role{},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantTeams: 1,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Tier: "mid"},
					reviewers: []Role{},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					teams:     1,
				},
			},
		},
		{
			name: "final gate off",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
review_cadence = "phase"
max_rounds = 2
`,
			design: startDesign,
			wantLabels: []string{
				"single session",
				"orchestrated",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "orchestrated",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Tier: "mid"},
				Reviewers: []Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadencePhase,
				MaxRounds: 2,
			},
			wantTeams: 1,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Tier: "mid"},
					reviewers: []Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadencePhase,
					maxRounds: 2,
					teams:     1,
				},
			},
		},
		{
			name: "final gate verify only",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
review_cadence = "phase"
max_rounds = 2

[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."
`,
			design: startDesign,
			wantLabels: []string{
				"single session",
				"orchestrated",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "orchestrated",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Tier: "mid"},
				Reviewers: []Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadencePhase,
				MaxRounds: 2,
			},
			wantFinal: &FinalLineup{Worker: Role{Harness: "claude", Tier: "mid"}, MaxRounds: 2},
			wantTeams: 1,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Tier: "mid"},
					reviewers: []Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadencePhase,
					maxRounds: 2,
					final:     &FinalLineup{Worker: Role{Harness: "claude", Tier: "mid"}, MaxRounds: 2},
					teams:     1,
				},
			},
		},
		{
			name: "final gate reviewers set",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
max_rounds = 2

[implement.final]
reviewers = ["opencode:top"]
`,
			design: startDesign,
			wantLabels: []string{
				"single session",
				"orchestrated",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "orchestrated",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Tier: "mid"},
				Reviewers: []Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &FinalLineup{
				Worker:        Role{Harness: "claude", Tier: "mid"},
				Reviewers:     []Role{{Harness: "opencode", Tier: "top"}},
				ReviewersFrom: FinalReviewersFromFinal,
				MaxRounds:     2,
			},
			wantTeams: 1,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Tier: "mid"},
					reviewers: []Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Tier: "mid"},
						Reviewers:     []Role{{Harness: "opencode", Tier: "top"}},
						ReviewersFrom: FinalReviewersFromFinal,
						MaxRounds:     2,
					},
					teams: 1,
				},
			},
		},
		{
			name:   "final gate reviewers inherited from change phases",
			toml:   startPlainTOML,
			design: startDesign,
			wantLabels: []string{
				"single session",
				"orchestrated",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "orchestrated",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Tier: "mid"},
				Reviewers: []Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &FinalLineup{
				Worker:        Role{Harness: "claude", Tier: "mid"},
				Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
				ReviewersFrom: FinalReviewersFromRun,
				MaxRounds:     2,
			},
			wantTeams: 1,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Tier: "mid"},
					reviewers: []Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Tier: "mid"},
						Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
						ReviewersFrom: FinalReviewersFromRun,
						MaxRounds:     2,
					},
					teams: 1,
				},
			},
		},
		{
			name:   "parallel group design",
			toml:   startPlainTOML + "\nteams = 2\n",
			design: startGroupDesign,
			wantLabels: []string{
				"single session",
				"orchestrated",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "orchestrated",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Tier: "mid"},
				Reviewers: []Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &FinalLineup{
				Worker:        Role{Harness: "claude", Tier: "mid"},
				Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
				ReviewersFrom: FinalReviewersFromRun,
				MaxRounds:     2,
			},
			wantTeams: 2,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 2},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Tier: "mid"},
					reviewers: []Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Tier: "mid"},
						Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
						ReviewersFrom: FinalReviewersFromRun,
						MaxRounds:     2,
					},
					teams: 2,
				},
			},
		},
		{
			name:    "AllowDone refuses a finished TODO",
			toml:    startPlainTOML,
			design:  startDoneDesign,
			wantErr: "all tasks in",
		},
		{
			name:       "AllowDone plans a finished TODO from phase one",
			toml:       startPlainTOML,
			design:     startDoneDesign,
			allowDone:  true,
			wantLabels: []string{"single session", "orchestrated"},
			wantStyle:  StyleOrchestrated,
			wantLabel:  "orchestrated",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Tier: "mid"},
				Reviewers: []Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &FinalLineup{
				Worker:        Role{Harness: "claude", Tier: "mid"},
				Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
				ReviewersFrom: FinalReviewersFromRun,
				MaxRounds:     2,
			},
			wantTeams:  1,
			checkTasks: true,
			wantDone:   2,
			wantTotal:  2,
			wantChoices: []startChoiceWant{
				{style: StyleSingle, label: "single session", worker: Role{Harness: "claude"}, maxRounds: 1, teams: 1},
				{
					style:     StyleOrchestrated,
					label:     "orchestrated",
					worker:    Role{Harness: "claude", Tier: "mid"},
					reviewers: []Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &FinalLineup{
						Worker:        Role{Harness: "claude", Tier: "mid"},
						Reviewers:     []Role{{Harness: "claude", Tier: "top"}},
						ReviewersFrom: FinalReviewersFromRun,
						MaxRounds:     2,
					},
					teams: 1,
				},
			},
		},
		{
			name: "max rounds flag beats complexity",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
max_rounds = 2

[implement.pairs.deep]
worker = "claude@deep-w"
reviewers = ["claude@deep-r"]

[implement.rating_pairs]
high = "deep"

[implement.complexity.high]
max_rounds = 5
`,
			design: `# Design

## TODO

### Phase 1: One
Complexity: high (big)
Risk: high (bad)
- [ ] Do it
`,
			flags:     map[string]string{"implement.max_rounds": "4"},
			maxRounds: true,
			wantLabels: []string{
				"single session",
				"Pair · deep · config",
				"orchestrated",
			},
			wantStyle: StyleOrchestrated,
			wantLabel: "Pair · deep · config",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Model: "deep-w"},
				Reviewers: []Role{{Harness: "claude", Model: "deep-r"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 4,
			},
			wantRoster: []PhaseLineup{{
				Phase:         1,
				PhaseName:     "Phase 1: One",
				Worker:        Role{Harness: "claude", Model: "deep-w"},
				Reviewers:     []Role{{Harness: "claude", Model: "deep-r"}},
				Cadence:       config.CadenceTask,
				CadenceSource: "suggested",
				CadenceReason: "risk high, complexity high",
			}},
			wantTeams: 1,
		},
		{
			name: "warnings read the machine",
			toml: startPlainTOML + `
[implement.pairs.risky]
worker = "claude@risky-worker"
reviewers = ["claude@risky-reviewer"]
`,
			design:     startDesign,
			pair:       "risky",
			machine:    fakeMachine{harnesses: map[string]PairHarness{"claude": {Installed: false}}},
			wantLabels: []string{"single session", "Pair · risky · flag", "orchestrated"},
			wantStyle:  StyleOrchestrated,
			wantLabel:  "Pair · risky · flag",
			wantRoles: Roles{
				Worker:    Role{Harness: "claude", Model: "risky-worker"},
				Reviewers: []Role{{Harness: "claude", Model: "risky-reviewer"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantRoster: []PhaseLineup{{
				Phase:         1,
				PhaseName:     "Phase 1: Storage",
				Worker:        Role{Harness: "claude", Model: "risky-worker"},
				Reviewers:     []Role{{Harness: "claude", Model: "risky-reviewer"}},
				Cadence:       config.CadenceChange,
				CadenceSource: "suggested",
			}},
			wantFinal: &FinalLineup{
				Worker:        Role{Harness: "claude", Model: "risky-worker"},
				Reviewers:     []Role{{Harness: "claude", Model: "risky-reviewer"}},
				ReviewersFrom: FinalReviewersFromPair,
				MaxRounds:     2,
			},
			wantTeams:    1,
			wantWarnings: []string{"claude is not installed"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			flags := StartFlags{
				Profile:   tc.profile != "",
				MaxRounds: tc.maxRounds,
				Pair:      tc.pair,
				SetsRoles: tc.setsRoles,
			}
			loaded := startLoaded(t, tc.toml, tc.profile, tc.flags)
			cfg := loaded.Config
			var profiles map[string]config.Config
			profileOrigins := map[string]map[string]config.Origin{}
			if tc.loadProfiles {
				profiles = map[string]config.Config{}
				for name, profile := range startProfiles(t, tc.toml, tc.flags) {
					profiles[name] = profile.Config
					profileOrigins[name] = profile.Origins
				}
			}
			machine := tc.machine
			if machine == nil {
				machine = startMachine()
			}
			prepared, err := PrepareStart(StartRequest{
				Config:         cfg,
				Changes:        startChangeStore(t, tc.design),
				Slug:           "rate-limit-api",
				Profiles:       profiles,
				Origins:        loaded.Origins,
				ProfileOrigins: profileOrigins,
				Flags:          flags,
				Machine:        machine,
				AllowDone:      tc.allowDone,
			})
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, prepared.Brief)
			require.NotNil(t, prepared.Todo)
			assert.Same(t, prepared.Brief.Todo(), prepared.Todo)

			labels := make([]string, 0, len(prepared.Plan.Choices))
			for _, choice := range prepared.Plan.Choices {
				labels = append(labels, choice.Label)
			}
			assert.Equal(t, tc.wantLabels, labels)

			def := prepared.Plan.Default()
			assert.Equal(t, tc.wantStyle, def.Style)
			assert.Equal(t, tc.wantLabel, def.Label)
			assert.Equal(t, tc.wantProfile, def.Profile)
			assert.Equal(t, tc.wantRoles, def.Roles)
			assert.Equal(t, tc.wantRoster, def.Roster)
			assert.Equal(t, tc.wantFinal, def.Final)
			assert.Equal(t, tc.wantTeams, def.Teams)
			if tc.wantRisk != "" {
				assert.Equal(t, tc.wantRisk, string(prepared.Brief.Ratings.Risk))
			}

			var warnings []string
			for _, warning := range prepared.Warnings {
				warnings = append(warnings, warning.Text)
			}
			assert.Equal(t, tc.wantWarnings, warnings)

			if tc.checkTasks {
				done, total := prepared.Todo.Counts()
				assert.Equal(t, tc.wantDone, prepared.Brief.Done)
				assert.Equal(t, tc.wantTotal, prepared.Brief.Total)
				assert.Equal(t, tc.wantDone, done)
				assert.Equal(t, tc.wantTotal, total)
				assert.Equal(t, change.Task{}, prepared.Brief.Next)
			}
			if tc.wantChoices == nil {
				return
			}
			require.Len(t, prepared.Plan.Choices, len(tc.wantChoices))
			for i, want := range tc.wantChoices {
				got := prepared.Plan.Choices[i]
				assert.Equal(t, want.style, got.Style, "choice[%d].Style", i)
				assert.Equal(t, want.label, got.Label, "choice[%d].Label", i)
				assert.Equal(t, want.profile, got.Profile, "choice[%d].Profile", i)
				assert.Equal(t, want.worker, got.Roles.Worker, "choice[%d].Roles.Worker", i)
				assert.Equal(t, want.reviewers, got.Roles.Reviewers, "choice[%d].Roles.Reviewers", i)
				assert.Equal(t, want.cadence, got.Roles.Cadence, "choice[%d].Roles.Cadence", i)
				assert.Equal(t, want.maxRounds, got.Roles.MaxRounds, "choice[%d].Roles.MaxRounds", i)
				assert.Len(t, got.Roster, want.rosterLen, "choice[%d].Roster", i)
				assert.Equal(t, want.final, got.Final, "choice[%d].Final", i)
				assert.Equal(t, want.teams, got.Teams, "choice[%d].Teams", i)
			}
		})
	}
}

func TestPrepareStartReportsGateProblem(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		toml    string
		design  string
		profile string
		flags   map[string]string
		want    bool
	}{
		{name: "no checks", toml: startPlainTOML, want: true},
		{
			name: "verify has a check",
			toml: startPlainTOML + `
[[implement.verify.checks]]
name = "test"
run = "go test ./..."
`,
		},
		{
			name: "only the final gate has a check",
			toml: startPlainTOML + `
[[implement.final.verify.checks]]
name = "test"
run = "go test ./..."
`,
		},
		{
			name:  "the switch turns it off",
			toml:  startPlainTOML,
			flags: map[string]string{"implement.require_checks": "false"},
		},
		{
			name: "a risk overlay adds the final check",
			toml: startPlainTOML + `
[implement.pairs.careful]
worker = "claude@careful-worker"
reviewers = ["claude@careful-reviewer"]

[implement.rating_pairs]
high = "careful"

[[implement.risk.high.final.verify.checks]]
name = "test"
run = "go test ./..."
`,
			design: startRatingDesign,
		},
		{
			name:    "a profile adds the final check",
			profile: "checked",
			toml: startPlainTOML + `
[implement.profiles.checked]
worker = "claude@checked-worker"
reviewers = ["claude@checked-reviewer"]

[[implement.profiles.checked.final.verify.checks]]
name = "test"
run = "go test ./..."
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			design := tt.design
			if design == "" {
				design = startDesign
			}
			cfg := startConfig(t, tt.toml, "", tt.flags)
			var profiles map[string]config.Config
			if tt.profile != "" {
				cfg.Implement.Profile = tt.profile
				profiles = map[string]config.Config{
					tt.profile: startConfig(t, tt.toml, tt.profile, tt.flags),
				}
			}
			prepared, err := PrepareStart(StartRequest{
				Config:   cfg,
				Changes:  startChangeStore(t, design),
				Slug:     "rate-limit-api",
				Profiles: profiles,
				Machine:  startMachine(),
			})
			require.NoError(t, err)
			gate := prepared.Plan.Default().Gate
			if !tt.want {
				assert.Nil(t, gate)
				return
			}
			require.NotNil(t, gate)
			assert.Contains(t, gate.Text, "implement.verify")
		})
	}
}
