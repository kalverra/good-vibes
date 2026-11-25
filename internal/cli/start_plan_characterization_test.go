package cli_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/tui"
)

func TestStartPlanCharacterization(t *testing.T) {
	t.Parallel()

	type wantStyle struct {
		name      string
		label     string
		profile   string
		worker    orchestrate.Role
		reviewers []orchestrate.Role
		cadence   string
		maxRounds int
		rosterLen int
		final     *orchestrate.FinalLineup
		teams     int
	}

	const ratingConfigTOML = `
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
	const ratingMultiPhaseDesign = `# Design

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

	cases := []struct {
		name              string
		toml              string
		design            string
		args              []string
		wantPrint         string
		wantStyle         string
		wantProfile       string
		wantProfileName   string
		wantProfileSource string
		wantMode          string
		wantInitial       orchestrate.Roles
		wantRoster        []orchestrate.PhaseLineup
		wantFinal         *orchestrate.FinalLineup
		wantTeams         int
		wantStyles        []wantStyle
	}{
		{
			name: "plain config",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
max_rounds = 2
`,
			wantPrint: "style orchestrated\n" +
				"worker claude:mid\n" +
				"reviewer 1 claude:top\n" +
				"roster 1\n" +
				"Phase 1: Storage · worker claude:mid; final review\n" +
				"final gate · worker claude:mid; reviewers claude:top (from run)\n" +
				"final verify none\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle: tui.StyleOrchestrated,
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &orchestrate.FinalLineup{
				Worker:        orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers:     []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				ReviewersFrom: "run",
				MaxRounds:     2,
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
					reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Tier: "mid"},
						Reviewers:     []orchestrate.Role{{Harness: "claude", Tier: "top"}},
						ReviewersFrom: "run",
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
			wantPrint: "profile careful (from implement.profile)\n" +
				"worker claude@careful-worker\n" +
				"reviewer 1 claude@careful-reviewer\n" +
				"roster 1\n" +
				"Phase 1: Storage · worker claude@careful-worker; reviewers claude@careful-reviewer; review per phase\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 5\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle:         tui.StyleOrchestrated,
			wantProfile:       "careful",
			wantProfileName:   "careful",
			wantProfileSource: "implement.profile",
			wantMode:          "careful",
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
				Cadence:   config.CadencePhase,
				MaxRounds: 5,
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "careful",
					profile:   "careful",
					worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
			},
		},
		{
			name:   "--profile flag",
			toml:   ratingConfigTOML,
			design: ratingMultiPhaseDesign,
			args:   []string{"--profile", "careful"},
			wantPrint: "complexity high, risk high\n" +
				"profile careful (from --profile)\n" +
				"worker claude@careful-worker\n" +
				"reviewer 1 claude@careful-reviewer\n" +
				"roster 3\n" +
				"Phase 1: Storage · [c:low r:low] · worker claude@careful-worker; reviewers claude@careful-reviewer; review per phase\n" +
				"Phase 2: API · [c:high r:high] · worker claude@careful-worker; reviewers claude@careful-reviewer; review per phase\n" +
				"Phase 3: Docs · worker claude@careful-worker; reviewers claude@careful-reviewer; review per phase\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 5\n" +
				"tasks 0/3\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle:         tui.StyleOrchestrated,
			wantProfile:       "careful",
			wantProfileName:   "careful",
			wantProfileSource: "--profile",
			wantMode:          "careful",
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
				Cadence:   config.CadencePhase,
				MaxRounds: 5,
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "Pair · careful · config",
					worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					rosterLen: 3,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Model: "careful-worker"},
						Reviewers:     []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
						ReviewersFrom: "pair",
						MaxRounds:     5,
					},
					teams: 1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "careful",
					profile:   "careful",
					worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "quick",
					profile:   "quick",
					worker:    orchestrate.Role{Harness: "claude", Model: "quick-worker"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "quick-reviewer"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Model: "quick-worker"},
						Reviewers:     []orchestrate.Role{{Harness: "claude", Model: "quick-reviewer"}},
						ReviewersFrom: "run",
						MaxRounds:     2,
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
			wantPrint: "complexity high, risk high\n" +
				"style orchestrated\n" +
				"pair careful (from config)\n" +
				"worker claude@careful-worker\n" +
				"reviewer 1 claude@careful-reviewer\n" +
				"roster 1\n" +
				"Phase 1: Storage · [c:high r:high] · worker claude@careful-worker; reviewers claude@careful-reviewer; review per phase\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 5\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle: tui.StyleOrchestrated,
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 5,
			},
			wantRoster: []orchestrate.PhaseLineup{
				{
					Phase:     1,
					PhaseName: "Phase 1: Storage",
					Worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					Reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					Cadence:   config.CadencePhase,
				},
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "Pair · careful · config",
					worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadenceChange,
					maxRounds: 5,
					rosterLen: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
					reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Tier: "mid"},
						Reviewers:     []orchestrate.Role{{Harness: "claude", Tier: "top"}},
						ReviewersFrom: "run",
						MaxRounds:     2,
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
			design: ratingMultiPhaseDesign,
			wantPrint: "complexity high, risk high\n" +
				"style orchestrated\n" +
				"pair careful (from config)\n" +
				"worker claude@careful-worker\n" +
				"reviewer 1 claude@careful-reviewer\n" +
				"roster 3\n" +
				"Phase 1: Storage · [c:low r:low] · worker claude@careful-worker; final review\n" +
				"Phase 2: API · [c:high r:high] · worker claude@careful-worker; reviewers claude@careful-reviewer; review per phase\n" +
				"Phase 3: Docs · worker claude@careful-worker; final review\n" +
				"final gate · worker claude@careful-worker; reviewers claude@careful-reviewer (from pair)\n" +
				"final verify none\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 5\n" +
				"tasks 0/3\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle: tui.StyleOrchestrated,
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 5,
			},
			wantRoster: []orchestrate.PhaseLineup{
				{
					Phase:     1,
					PhaseName: "Phase 1: Storage",
					Worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					Reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					Cadence:   config.CadenceChange,
				},
				{
					Phase:     2,
					PhaseName: "Phase 2: API",
					Worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					Reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					Cadence:   config.CadencePhase,
				},
				{
					Phase:     3,
					PhaseName: "Phase 3: Docs",
					Worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					Reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					Cadence:   config.CadenceChange,
				},
			},
			wantFinal: &orchestrate.FinalLineup{
				Worker:        orchestrate.Role{Harness: "claude", Model: "careful-worker"},
				Reviewers:     []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
				ReviewersFrom: "pair",
				MaxRounds:     5,
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "Pair · careful · config",
					worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadenceChange,
					maxRounds: 5,
					rosterLen: 3,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Model: "careful-worker"},
						Reviewers:     []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
						ReviewersFrom: "pair",
						MaxRounds:     5,
					},
					teams: 1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Model: "quick-worker"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "quick-reviewer"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Model: "quick-worker"},
						Reviewers:     []orchestrate.Role{{Harness: "claude", Model: "quick-reviewer"}},
						ReviewersFrom: "run",
						MaxRounds:     2,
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
			wantPrint: "complexity high, risk high\n" +
				"style orchestrated\n" +
				"worker claude:mid\n" +
				"reviewer 1 claude:top\n" +
				"roster 1\n" +
				"Phase 1: Storage · [c:high r:high] · worker claude:mid; final review\n" +
				"final gate · worker claude:mid; reviewers claude:top (from run)\n" +
				"final verify none\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle: tui.StyleOrchestrated,
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &orchestrate.FinalLineup{
				Worker:        orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers:     []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				ReviewersFrom: "run",
				MaxRounds:     2,
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
					reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Tier: "mid"},
						Reviewers:     []orchestrate.Role{{Harness: "claude", Tier: "top"}},
						ReviewersFrom: "run",
						MaxRounds:     2,
					},
					teams: 1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "careful",
					profile:   "careful",
					worker:    orchestrate.Role{Harness: "claude", Model: "careful-worker"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "careful-reviewer"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
			},
		},
		{
			name:   "worker and reviewer overrides suppress rating roster",
			toml:   ratingConfigTOML,
			design: ratingMultiPhaseDesign,
			args:   []string{"--worker", "claude@override-w", "--reviewer", "claude@override-r"},
			wantPrint: "complexity high, risk high\n" +
				"style orchestrated\n" +
				"worker claude@override-w\n" +
				"reviewer 1 claude@override-r\n" +
				"roster 3\n" +
				"Phase 1: Storage · [c:low r:low] · worker claude@override-w; final review\n" +
				"Phase 2: API · [c:high r:high] · worker claude@override-w; final review\n" +
				"Phase 3: Docs · worker claude@override-w; final review\n" +
				"final gate · worker claude@override-w; reviewers claude@override-r (from run)\n" +
				"final verify none\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/3\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle: tui.StyleOrchestrated,
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Model: "override-w"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Model: "override-r"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &orchestrate.FinalLineup{
				Worker:        orchestrate.Role{Harness: "claude", Model: "override-w"},
				Reviewers:     []orchestrate.Role{{Harness: "claude", Model: "override-r"}},
				ReviewersFrom: "run",
				MaxRounds:     2,
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Model: "override-w"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "override-r"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Model: "override-w"},
						Reviewers:     []orchestrate.Role{{Harness: "claude", Model: "override-r"}},
						ReviewersFrom: "run",
						MaxRounds:     2,
					},
					teams: 1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "careful",
					profile:   "careful",
					worker:    orchestrate.Role{Harness: "claude", Model: "override-w"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "override-r"}},
					cadence:   config.CadencePhase,
					maxRounds: 5,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "quick",
					profile:   "quick",
					worker:    orchestrate.Role{Harness: "claude", Model: "override-w"},
					reviewers: []orchestrate.Role{{Harness: "claude", Model: "override-r"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Model: "override-w"},
						Reviewers:     []orchestrate.Role{{Harness: "claude", Model: "override-r"}},
						ReviewersFrom: "run",
						MaxRounds:     2,
					},
					teams: 1,
				},
			},
		},
		{
			name: "no-reviewers",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
max_rounds = 2
`,
			args: []string{"--no-reviewers"},
			wantPrint: "style orchestrated\n" +
				"worker claude:mid\n" +
				"no review\n" +
				"roster 1\n" +
				"Phase 1: Storage · worker claude:mid; no review\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle: tui.StyleOrchestrated,
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers: []orchestrate.Role{},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
					reviewers: []orchestrate.Role{},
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
			wantPrint: "style orchestrated\n" +
				"worker claude:mid\n" +
				"reviewer 1 claude:top\n" +
				"roster 1\n" +
				"Phase 1: Storage · worker claude:mid; reviewers claude:top; review per phase\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle: tui.StyleOrchestrated,
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadencePhase,
				MaxRounds: 2,
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
					reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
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
			wantPrint: "style orchestrated\n" +
				"worker claude:mid\n" +
				"reviewer 1 claude:top\n" +
				"roster 1\n" +
				"Phase 1: Storage · worker claude:mid; reviewers claude:top; review per phase\n" +
				"final gate · worker claude:mid; reviewers none\n" +
				"final verify go test -race ./...\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle: tui.StyleOrchestrated,
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadencePhase,
				MaxRounds: 2,
			},
			wantFinal: &orchestrate.FinalLineup{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				MaxRounds: 2,
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
					reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadencePhase,
					maxRounds: 2,
					final: &orchestrate.FinalLineup{
						Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
						MaxRounds: 2,
					},
					teams: 1,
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
			wantPrint: "style orchestrated\n" +
				"worker claude:mid\n" +
				"reviewer 1 claude:top\n" +
				"roster 1\n" +
				"Phase 1: Storage · worker claude:mid; final review\n" +
				"final gate · worker claude:mid; reviewers opencode:top\n" +
				"final verify none\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle: tui.StyleOrchestrated,
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &orchestrate.FinalLineup{
				Worker:        orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers:     []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
				ReviewersFrom: "final",
				MaxRounds:     2,
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
					reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Tier: "mid"},
						Reviewers:     []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
						ReviewersFrom: "final",
						MaxRounds:     2,
					},
					teams: 1,
				},
			},
		},
		{
			name: "final gate reviewers inherited from change phases",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
review_cadence = "change"
max_rounds = 2
`,
			wantPrint: "style orchestrated\n" +
				"worker claude:mid\n" +
				"reviewer 1 claude:top\n" +
				"roster 1\n" +
				"Phase 1: Storage · worker claude:mid; final review\n" +
				"final gate · worker claude:mid; reviewers claude:top (from run)\n" +
				"final verify none\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
			wantStyle: tui.StyleOrchestrated,
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &orchestrate.FinalLineup{
				Worker:        orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers:     []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				ReviewersFrom: "run",
				MaxRounds:     2,
			},
			wantTeams: 1,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     1,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
					reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Tier: "mid"},
						Reviewers:     []orchestrate.Role{{Harness: "claude", Tier: "top"}},
						ReviewersFrom: "run",
						MaxRounds:     2,
					},
					teams: 1,
				},
			},
		},
		{
			name:   "parallel group design",
			design: implementGroupDesign,
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
max_rounds = 2
teams = 2
`,
			wantPrint: "style orchestrated\n" +
				"worker claude:mid\n" +
				"reviewer 1 claude:top\n" +
				"roster 4\n" +
				"Phase 1: Base first · worker claude:mid; final review\n" +
				"Phase 2: Base second · worker claude:mid; final review\n" +
				"Phase 3: Panel first · worker claude:mid; final review\n" +
				"Phase 4: Panel second · worker claude:mid; final review\n" +
				"final gate · worker claude:mid; reviewers claude:top (from run)\n" +
				"final verify none\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"teams: 2 (groups: base, panel)\n" +
				"tasks 0/4\n" +
				"next Phase 1: Base first: Add the first base task\n",
			wantStyle: tui.StyleOrchestrated,
			wantInitial: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				Cadence:   config.CadenceChange,
				MaxRounds: 2,
			},
			wantFinal: &orchestrate.FinalLineup{
				Worker:        orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers:     []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				ReviewersFrom: "run",
				MaxRounds:     2,
			},
			wantTeams: 2,
			wantStyles: []wantStyle{
				{
					name:      tui.StyleSingle,
					label:     "single session",
					worker:    orchestrate.Role{Harness: "claude"},
					maxRounds: 1,
					teams:     2,
				},
				{
					name:      tui.StyleOrchestrated,
					label:     "orchestrated",
					worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
					reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
					cadence:   config.CadenceChange,
					maxRounds: 2,
					final: &orchestrate.FinalLineup{
						Worker:        orchestrate.Role{Harness: "claude", Tier: "mid"},
						Reviewers:     []orchestrate.Role{{Harness: "claude", Tier: "top"}},
						ReviewersFrom: "run",
						MaxRounds:     2,
					},
					teams: 2,
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.mustRun("init", "--harness", "claude")
			h.designedChange()
			if tc.design != "" {
				require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(tc.design)))
				h.mustRun("design", "rate-limit-api")
			}
			require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(tc.toml)))

			printArgs := append([]string{"implement", "rate-limit-api", "--print"}, tc.args...)
			out := h.mustRun(printArgs...)
			assert.Equal(t, tc.wantPrint, out)

			var seen tui.PickOptions
			h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
				seen = opts
				return nil, tui.ErrCanceled
			}
			previewArgs := append([]string{"implement", "rate-limit-api"}, tc.args...)
			h.mustRun(previewArgs...)

			require.NotNil(t, seen.Start)
			def := seen.Start.Default()
			assert.Equal(t, tc.wantStyle, def.Style)
			assert.Equal(t, tc.wantProfile, def.Profile)
			assert.Equal(t, tc.wantProfileName, seen.ProfileName)
			assert.Equal(t, tc.wantProfileSource, seen.ProfileSource)
			assert.Equal(t, tc.wantMode, seen.Mode)
			assert.Equal(t, tc.wantInitial, def.Roles)
			assert.Equal(t, tc.wantRoster, def.Roster)
			assert.Equal(t, tc.wantFinal, def.Final)
			assert.Equal(t, tc.wantTeams, def.Teams)

			require.Len(t, seen.Start.Choices, len(tc.wantStyles))
			for i, ws := range tc.wantStyles {
				got := seen.Start.Choices[i]
				assert.Equal(t, ws.name, got.Style, "style[%d].Style", i)
				assert.Equal(t, ws.label, got.Label, "style[%d].Label", i)
				assert.Equal(t, ws.profile, got.Profile, "style[%d].Profile", i)
				assert.Equal(t, ws.worker, got.Roles.Worker, "style[%d].Roles.Worker", i)
				assert.Equal(t, ws.reviewers, got.Roles.Reviewers, "style[%d].Roles.Reviewers", i)
				assert.Equal(t, ws.cadence, got.Roles.Cadence, "style[%d].Roles.Cadence", i)
				assert.Equal(t, ws.maxRounds, got.Roles.MaxRounds, "style[%d].Roles.MaxRounds", i)
				assert.Len(t, got.Roster, ws.rosterLen, "style[%d].Roster", i)
				assert.Equal(t, ws.final, got.Final, "style[%d].Final", i)
				assert.Equal(t, ws.teams, got.Teams, "style[%d].Teams", i)
			}
		})
	}
}
