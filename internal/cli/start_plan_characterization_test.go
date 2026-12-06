package cli_test

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/tui"
)

func TestStartPlanCharacterization(t *testing.T) {
	t.Parallel()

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

	// The gate is on for these fixtures, so a run with no project checks
	// prints why it would be refused. A fixture with a check omits it.
	blocked := "blocked: no project checks in implement.verify or implement.final.verify; " +
		"run the gv-configure skill (good-vibes guide configure), or set implement.require_checks = false\n"

	cases := []struct {
		name      string
		toml      string
		local     string
		design    string
		args      []string
		wantPrint string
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
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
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
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 5\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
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
				"Phase 1: Storage · [c:low r:low] · worker claude@careful-worker; no review\n" +
				"Phase 2: API · [c:high r:high] · worker claude@careful-worker; reviewers claude@careful-reviewer; review per phase\n" +
				"Phase 3: Docs · worker claude@careful-worker; reviewers claude@careful-reviewer; review per phase\n" +
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 5\n" +
				"tasks 0/3\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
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
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 5\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
		},
		{
			name: "a risk overlay adds the final check",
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

[[implement.risk.high.final.verify.checks]]
name = "test"
run = "go test ./..."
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
				"final gate · worker claude@careful-reviewer; reviewers none; suggested · high-rated change\n" +
				"final verify go test ./...\n" +
				"checks from project: good-vibes.toml\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 5\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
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
				"final gate · worker claude@careful-reviewer; reviewers claude@careful-reviewer (from pair); suggested · high-rated change\n" +
				"final verify none\n" +
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 5\n" +
				"tasks 0/3\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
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
				"Phase 1: Storage · [c:high r:high] · worker claude:mid; reviewers claude:top; review per task; suggested · risk high, complexity high\n" +
				"final gate · worker claude:top; reviewers claude:top (from run); suggested · high-rated change\n" +
				"final verify none\n" +
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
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
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/3\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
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
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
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
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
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
				"checks from project: good-vibes.toml\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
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
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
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
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
		},
		{
			name: "parallel group design",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
max_rounds = 2
teams = 2
`,
			design: implementGroupDesign,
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
				"checks none\n" +
				blocked +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"teams: 2 (groups: base, panel)\n" +
				"tasks 0/4\n" +
				"next Phase 1: Base first: Add the first base task\n",
		},
		{
			name: "checks from the local file only",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
max_rounds = 2
`,
			local: `
[[implement.verify.checks]]
name = "test"
run = "go test ./..."
`,
			wantPrint: "style orchestrated\n" +
				"worker claude:mid\n" +
				"reviewer 1 claude:top\n" +
				"roster 1\n" +
				"Phase 1: Storage · worker claude:mid; final review\n" +
				"final gate · worker claude:mid; reviewers claude:top (from run)\n" +
				"final verify none\n" +
				"checks from local: good-vibes.local.toml\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
		},
		{
			name: "checks from the project and local files",
			toml: `
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
max_rounds = 2

[[implement.verify.checks]]
name = "test"
run = "go test ./..."
`,
			local: `
[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."
`,
			wantPrint: "style orchestrated\n" +
				"worker claude:mid\n" +
				"reviewer 1 claude:top\n" +
				"roster 1\n" +
				"Phase 1: Storage · worker claude:mid; final review\n" +
				"final gate · worker claude:mid; reviewers claude:top (from run)\n" +
				"final verify go test -race ./...\n" +
				"checks from project: good-vibes.toml, local: good-vibes.local.toml\n" +
				"ship ask\n" +
				"ui plain\n" +
				"max rounds 2\n" +
				"tasks 0/2\n" +
				"next Phase 1: Storage: Add the rate_limits table\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			// Turn the gate on so the fixtures show the refusal; a fixture
			// with a check proves the line disappears. The flag wins over the
			// harness's usual off switch.
			h.env = []string{"GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS=true"}
			h.mustRun("init", "--harness", "claude")
			h.designedChange()
			if tc.design != "" {
				require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(tc.design)))
				h.mustRun("design", "rate-limit-api")
			}
			require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(tc.toml)))
			if tc.local != "" {
				require.NoError(t, fsx.WriteFile(h.path("good-vibes.local.toml"), []byte(tc.local)))
			}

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

			assertPreviewMatchesPrint(t, seen, out)
		})
	}
}

// TestPrintWithoutProjectFileLeadsWithTheLocalFile covers an un-adopted repo:
// the refusal names good-vibes.local.toml, and a check there passes the gate.
func TestPrintWithoutProjectFileLeadsWithTheLocalFile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env = []string{"GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS=true"}
	h.mustRun("init", "--harness", "claude")
	h.designedChange()
	require.NoError(t, os.Remove(h.path("good-vibes.toml")))

	args := []string{
		"implement", "rate-limit-api", "--print",
		"--style", "orchestrated", "--worker", "claude:mid", "--reviewer", "claude:top",
	}

	out := h.mustRun(args...)
	assert.Contains(t, out, "checks none")
	assert.Contains(t, out, "blocked: no checks in implement.verify or implement.final.verify; "+
		"add the repo's own checks to good-vibes.local.toml")

	require.NoError(t, fsx.WriteFile(h.path("good-vibes.local.toml"), []byte(`
[[implement.verify.checks]]
name = "test"
run = "go test ./..."
`)))
	out = h.mustRun(args...)
	assert.Contains(t, out, "checks from local: good-vibes.local.toml")
	assert.NotContains(t, out, "blocked:")
}

// assertPreviewMatchesPrint checks that the preview opens on the plan --print
// wrote: the same style, worker, reviewers, and roster.
func assertPreviewMatchesPrint(t *testing.T, seen tui.PickOptions, out string) {
	t.Helper()
	require.NotNil(t, seen.Start)
	require.NotNil(t, seen.Brief)
	def := seen.Start.Default()
	style, worker, reviewers, roster := printedPlan(t, out)
	// A profile hides the style line. Every case here keeps the orchestrated
	// style the base config sets.
	if style == "" {
		style = tui.StyleOrchestrated
	}
	assert.Equal(t, style, def.Style)
	assert.Equal(t, worker, def.Roles.Worker.String())
	assert.Equal(t, reviewers, roleNames(def.Roles.Reviewers))
	assert.Len(t, def.FillRoster(seen.Brief.Phases), roster)

	blocked := strings.Contains(out, "blocked: ")
	assert.Equal(t, blocked, def.Gate != nil, "preview carries the blocked line --print writes")
	if blocked {
		assert.Contains(t, out, "blocked: "+def.Gate.Text)
	}
	assert.Equal(t, printedChecksFrom(t, out), def.ChecksFrom,
		"preview carries the checks source --print writes")
}

// printedChecksFrom reads the checks source line from --print's text.
func printedChecksFrom(t *testing.T, out string) string {
	t.Helper()
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, "checks from ") || line == "checks none" {
			return line
		}
	}
	t.Fatalf("no checks source line in:\n%s", out)
	return ""
}

// printedPlan reads the default plan from --print's text. Style is empty when
// a profile replaces the style line.
func printedPlan(t *testing.T, out string) (style, worker string, reviewers []string, roster int) {
	t.Helper()
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "style "):
			style = strings.TrimPrefix(line, "style ")
		case strings.HasPrefix(line, "worker "):
			worker = strings.TrimPrefix(line, "worker ")
		case strings.HasPrefix(line, "reviewer "):
			fields := strings.Fields(line)
			require.Len(t, fields, 3, "reviewer line %q", line)
			reviewers = append(reviewers, fields[2])
		case strings.HasPrefix(line, "roster "):
			n, err := strconv.Atoi(strings.TrimPrefix(line, "roster "))
			require.NoError(t, err, "roster line %q", line)
			roster = n
		}
	}
	return style, worker, reviewers, roster
}

// roleNames renders each role as the flags and print lines spell it.
func roleNames(roles []orchestrate.Role) []string {
	if len(roles) == 0 {
		return nil
	}
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		names = append(names, role.String())
	}
	return names
}
