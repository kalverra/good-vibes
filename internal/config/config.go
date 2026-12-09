// Package config merges good-vibes configuration from embedded defaults, user
// and project TOML files, environment variables, and flags. It also records
// which layer supplied each value.
package config

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/pelletier/go-toml/v2"
	"golang.org/x/mod/semver"

	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/review"
)

// Config is the merged, typed configuration.
type Config struct {
	MinVersion string `toml:"min_version"`
	// UpgradeNotice prints a once-a-day line when a newer release exists. It
	// needs a terminal and a clean release build; false turns it off.
	UpgradeNotice  bool                     `toml:"upgrade_notice"`
	DefaultHarness string                   `toml:"default_harness"`
	Change         ChangeConfig             `toml:"change"`
	Flow           FlowConfig               `toml:"flow"`
	Quality        QualityConfig            `toml:"quality"`
	Herdr          HerdrConfig              `toml:"herdr"`
	Publish        PublishConfig            `toml:"publish"`
	Plan           PlanConfig               `toml:"plan"`
	Docs           DocsConfig               `toml:"docs"`
	Tickets        map[string]TicketSystem  `toml:"tickets"`
	Lenses         map[string]LensConfig    `toml:"lenses"`
	Harness        map[string]HarnessConfig `toml:"harness"`
	Implement      ImplementConfig          `toml:"implement"`
}

// TicketSystem configures how good-vibes fetches context for one ticket
// system. A change links a ticket as "<system>:<key>", and the key is passed
// to the system's fetch command.
type TicketSystem struct {
	// Fetch is an argv template, not a shell string. "{key}" is replaced in
	// every element with the ticket key. Empty means links work but fetching
	// fails, which `check` warns about.
	Fetch []string `toml:"fetch"`
	// URL is an optional page template for the ticket, shown by `status`.
	// "{key}" is replaced the same way.
	URL string `toml:"url"`
	// Timeout bounds one fetch. Empty means DefaultTicketTimeout.
	Timeout string `toml:"timeout"`
	// MaxBytes caps the text stored from one fetch. Zero means
	// DefaultTicketMaxBytes. The cut is marked in the text.
	MaxBytes int `toml:"max_bytes"`
}

// Ticket fetch defaults. The timeout keeps a hung command from stalling a
// skill, and the byte cap keeps a huge ticket from flooding an agent's context.
const (
	DefaultTicketTimeout  = 20 * time.Second
	DefaultTicketMaxBytes = 20000
)

// TicketKeyPlaceholder is replaced with the ticket key in a fetch argv and a
// URL template.
const TicketKeyPlaceholder = "{key}"

// Lens stages name the point in the flow a lens applies to.
const (
	LensStageProposal = "proposal"
	LensStageDesign   = "design"
	LensStageReview   = "review"
)

// lensStages is every stage a lens may apply to, in the order docs list them.
var lensStages = []string{LensStageProposal, LensStageDesign, LensStageReview}

// LensConfig declares one repo lens: a named section the flow scaffolds, checks,
// and hands to reviewers. Its meaning lives in a Markdown file the repo owns.
type LensConfig struct {
	// Title is the level-two heading the scaffold writes. Required.
	Title string `toml:"title"`
	// Guidance is the Markdown file whose body fills the section and the
	// reviewer prompt, either project-relative or under ~/.
	Guidance string `toml:"guidance"`
	// Stages lists where the lens applies: proposal, design, and review. Empty
	// means all three.
	Stages []string `toml:"stages"`
}

// StagesOrDefault returns the configured stages, or every stage when none are
// set. The result is a copy, so a caller cannot change the default.
func (l LensConfig) StagesOrDefault() []string {
	if len(l.Stages) == 0 {
		return append([]string(nil), lensStages...)
	}
	return append([]string(nil), l.Stages...)
}

// ticketSystemNamePattern mirrors change.TicketRef's system rule. Config cannot
// import change, because change loads docs and docs loads config, so the rule
// is repeated here to catch a table whose name no ticket can ever match.
var ticketSystemNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// lensNamePattern mirrors change.slugPattern. Config cannot import change, so
// the rule is repeated here to catch a table whose name no lens can use.
var lensNamePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// TimeoutDuration returns the fetch timeout, falling back to the default for an
// unset or invalid value. Load validates the value first.
func (t TicketSystem) TimeoutDuration() time.Duration {
	if t.Timeout == "" {
		return DefaultTicketTimeout
	}
	parsed, err := time.ParseDuration(t.Timeout)
	if err != nil || parsed <= 0 {
		return DefaultTicketTimeout
	}
	return parsed
}

// OutputLimit returns the byte cap for fetched text.
func (t TicketSystem) OutputLimit() int {
	if t.MaxBytes <= 0 {
		return DefaultTicketMaxBytes
	}
	return t.MaxBytes
}

// QualityConfig controls optional model quality data. An empty API key turns
// the Artificial Analysis source off.
type QualityConfig struct {
	APIKey string `toml:"api_key"`
}

// RedactedKey reports whether a config key holds a secret that must not be
// printed by `config show`.
func RedactedKey(key string) bool {
	return key == "quality.api_key"
}

// HerdrConfig controls the native Herdr desktop app setup.
type HerdrConfig struct {
	// App is "ask", "on", or "off". Ask offers the setup once inside the app;
	// on keeps it installed and current; off never asks.
	App string `toml:"app"`
}

// PlanConfig names the agents a planning consult uses. The role strings follow
// the same harness, tier, and model rules as implement roles.
type PlanConfig struct {
	// Advisor is the role that answers a consult. Required by `consult`.
	Advisor string `toml:"advisor"`
	// Critic is the role that critiques a proposal. Required by
	// `consult --critique`.
	Critic string `toml:"critic"`
	// AdvisorEffort is the reasoning level the advisor asks the harness for.
	// An empty value uses the harness default; `--effort` overrides it.
	AdvisorEffort string `toml:"advisor_effort"`
}

// PublishProviderGitHub selects the GitHub CLI provider for publishing pull
// requests.
const PublishProviderGitHub = "github"

// PublishConfig controls pushing finished branches and opening pull requests.
type PublishConfig struct {
	// Provider is "github" (default) or "".
	Provider string `toml:"provider"`
	// Remote is the git remote to push branches to (default "origin").
	Remote string `toml:"remote"`
	// Draft opens new pull requests as drafts by default (default true).
	Draft bool `toml:"draft"`
	// Base is the default trunk branch; empty auto-detects the remote default branch.
	Base string `toml:"base"`
}

// WaitConfig bounds how long a lane holds in place on a blocker.
type WaitConfig struct {
	// Timeout is the longest one hold lasts. Zero stops at once, as before.
	Timeout string `toml:"timeout"`
	// Poll is how often a lane re-runs a failed each_turn pre-check while it
	// holds. Zero uses the 30s default.
	Poll string `toml:"poll"`
}

// RetryConfig controls how a lane retries a turn a harness failed with a
// transient error.
type RetryConfig struct {
	// MaxTries is the total attempts at one turn, including the first. One
	// turns retries off.
	MaxTries int `toml:"max_tries"`
	// Backoff is the pause after a retryable failure. It doubles each try.
	Backoff string `toml:"backoff"`
	// Patterns are case-insensitive text that marks a retryable failure. The
	// error text and the last lines of the turn transcript are searched.
	Patterns []string `toml:"patterns"`
}

// ImplementConfig controls orchestrated runs.
type ImplementConfig struct {
	// Style selects how implement starts: "session" or "orchestrated".
	Style string `toml:"style"`
	// Profile names a saved set of run settings from implement.profiles.
	Profile string `toml:"profile"`
	// Worker is the worker role: harness, harness:tier, or harness@model. A
	// bare tier uses default_harness.
	Worker string `toml:"worker"`
	// Reviewers are reviewer roles. An empty list means verify only.
	Reviewers []string `toml:"reviewers"`
	// MaxRounds bounds attempts at one task before the run stops.
	MaxRounds int `toml:"max_rounds"`
	// Permissions is "edit" or "yolo". Yolo skips harness permission checks.
	Permissions string `toml:"permissions"`
	// ReviewerSession is "phase" or "task".
	ReviewerSession string `toml:"reviewer_session"`
	// ReviewCadence is "change", "phase", or "task". It is the default for
	// each phase. Change reviews once after the last phase against the whole
	// diff; phase reviews once per phase; task reviews after every task.
	ReviewCadence string `toml:"review_cadence"`
	// BlockingAfter is the last task or phase review round in which every
	// finding blocks. After it, only LateBlocking categories keep the review
	// open; the rest become follow-ups. A finding without a readable category
	// always blocks.
	BlockingAfter int `toml:"blocking_after"`
	// LateBlocking names the finding categories that still block after
	// BlockingAfter in task and phase reviews.
	LateBlocking []string `toml:"late_blocking"`
	// Teams bounds how many phases of a parallel group run at once. One runs
	// a group's phases in order in the run worktree.
	Teams int `toml:"teams"`
	// Commit records approved tasks as checkpoint, unsigned, sign, or none.
	Commit string `toml:"commit"`
	// Runner is "headless" or "herdr". Herdr runs agents in panes.
	Runner string `toml:"runner"`
	// UI is "auto", "dashboard", or "plain". Auto shows the live dashboard on
	// a terminal and plain output elsewhere.
	UI string `toml:"ui"`
	// HerdrSplit is the pane split direction, "right" or "down".
	HerdrSplit string `toml:"herdr_split"`
	// CallTimeout bounds one harness turn.
	CallTimeout string `toml:"call_timeout"`
	// Wait bounds how long a lane holds on a blocker before it stops.
	Wait WaitConfig `toml:"wait"`
	// Retry retries a turn a harness failed with a transient error.
	Retry RetryConfig `toml:"retry"`
	// MaxRunDuration bounds a whole run. Zero or empty means no limit.
	MaxRunDuration string `toml:"max_run_duration"`
	// RequireChecks refuses a new orchestrated run when neither gate has a
	// check, so verify never reports a pass it did not earn (default true).
	RequireChecks bool `toml:"require_checks"`
	// PreChecks are named readiness commands that must pass before implement
	// starts an agent.
	PreChecks map[string]PreCheckConfig `toml:"pre_checks"`
	// Verify configures the gate the binary runs after each worker turn.
	Verify VerifyConfig `toml:"verify"`
	// Final configures the gate that runs after the last phase.
	Final FinalConfig `toml:"final"`
	// Closeout configures the close-out turn after the final gate.
	Closeout CloseoutConfig `toml:"closeout"`
	// IgnoreHarnesses hides harnesses from discovery and the pickers.
	IgnoreHarnesses []string `toml:"ignore_harnesses"`
	// ReviewContext names files whose contents every reviewer prompt includes.
	ReviewContext []string `toml:"review_context"`
	// ReviewGenerated lists path globs whose files are generated and kept out
	// of source review. It adds to the built-in list.
	ReviewGenerated []string `toml:"review_generated"`
	// Prompts names replacement reviewer prompt templates.
	Prompts PromptConfig `toml:"prompts"`
	// Profiles are named sets of run settings that overlay the plain defaults.
	Profiles map[string]ProfileConfig `toml:"profiles"`
	// Pair names the worker-and-reviewer pair a run starts from. A profile may
	// set it.
	Pair string `toml:"pair"`
	// Pairs are named worker-and-reviewer lineups a run can start from.
	Pairs map[string]PairConfig `toml:"pairs"`
	// RatingPairs maps a rating level ("low", "medium", "high") to the name
	// of a pair in Pairs.
	RatingPairs map[string]string `toml:"rating_pairs"`
	// Complexity maps a complexity level ("low", "medium", "high") to a
	// round-budget override.
	Complexity map[string]ComplexityConfig `toml:"complexity"`
	// Risk maps a risk level ("low", "medium", "high") to cadence and
	// final-gate overrides.
	Risk map[string]RiskConfig `toml:"risk"`
	// Suggest tunes the suggested review cadence a new run starts with.
	Suggest SuggestConfig `toml:"suggest"`
}

// SuggestConfig is the rule a new run uses to suggest a review cadence per
// phase. A person's edit, a risk entry, and an explicit review_cadence all win
// over a suggestion.
type SuggestConfig struct {
	// Cadence maps a risk level ("low", "medium", "high") to the review
	// cadence a phase at that risk starts from.
	Cadence map[string]string `toml:"cadence"`
	// DeferLimit caps how many phases may keep the change cadence and defer to
	// the final gate. Zero turns the cap off. When more phases would defer, the
	// highest-rated ones move to the phase cadence.
	DeferLimit int `toml:"defer_limit"`
}

// PreCheckConfig is one named readiness check. An enabled check needs a run
// command and a remedy; a disabled check suppresses an inherited check with
// the same name.
type PreCheckConfig struct {
	// Run is the shell command run from the project root. An each_turn check
	// runs from the run worktree before every worker turn instead.
	Run string `toml:"run"`
	// Remedy says what to do when the command fails.
	Remedy string `toml:"remedy"`
	// Timeout bounds one run. Empty means DefaultPreCheckTimeout, or
	// MaxEachTurnTimeout for an each_turn check.
	Timeout string `toml:"timeout"`
	// EachTurn repeats the check before every worker turn in an orchestrated
	// run from the run worktree. It has no effect in a session.
	EachTurn bool `toml:"each_turn"`
	// Disabled suppresses an inherited check without running it.
	Disabled bool `toml:"disabled"`
}

// DefaultPreCheckTimeout bounds one readiness check.
const DefaultPreCheckTimeout = 10 * time.Second

// MaxEachTurnTimeout is the default time bound for one per-turn readiness
// check. A check that runs before every worker turn must stay quick.
const MaxEachTurnTimeout = 5 * time.Second

// preCheckNamePattern keeps pre-check names in the lowercase hyphenated config
// grammar, like lens and profile names.
var preCheckNamePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// TimeoutDuration returns the timeout, falling back to the default for an unset
// or invalid value. Load validates the value first.
func (p PreCheckConfig) TimeoutDuration() time.Duration {
	if p.Timeout == "" {
		if p.EachTurn {
			return MaxEachTurnTimeout
		}
		return DefaultPreCheckTimeout
	}
	parsed, err := time.ParseDuration(p.Timeout)
	if err != nil || parsed <= 0 {
		if p.EachTurn {
			return MaxEachTurnTimeout
		}
		return DefaultPreCheckTimeout
	}
	return parsed
}

// SortedPreCheckNames returns pre-check names in sorted order. The runner
// executes checks in this order, so output and tests never depend on map order.
func SortedPreCheckNames(checks map[string]PreCheckConfig) []string {
	names := make([]string, 0, len(checks))
	for name := range checks {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// PairConfig is one named worker-and-reviewer lineup a run can start from.
// Reviewers inherit the worker's harness unless they name one.
type PairConfig struct {
	// Worker is the run's worker role: harness, harness:tier,
	// harness@model, or a bare tier on default_harness.
	Worker string `toml:"worker"`
	// Reviewers are the run's reviewer roles. An empty list means verify only.
	Reviewers []string `toml:"reviewers"`
}

// ComplexityConfig overrides the run-wide round budget for a complexity level
// ("low", "medium", or "high").
type ComplexityConfig struct {
	// MaxRounds overrides implement.max_rounds when positive.
	MaxRounds int `toml:"max_rounds"`
}

// RiskConfig overrides review cadence and the final gate for a risk level
// ("low", "medium", or "high").
type RiskConfig struct {
	// ReviewCadence overrides implement.review_cadence: "change", "phase", or
	// "task".
	ReviewCadence string `toml:"review_cadence"`
	// Final overlays implement.final when the change's max risk matches this
	// level. It has no reviewers: the run's pair owns the final reviewers.
	Final RiskFinalConfig `toml:"final"`
}

// RiskFinalConfig overlays implement.final for one risk level. Reviewers are
// not part of it, because the pair supplies them.
type RiskFinalConfig struct {
	// Worker is the final gate's worker role. Empty inherits the last phase's
	// worker.
	Worker string `toml:"worker"`
	// MaxRounds bounds fix rounds in the gate. Zero inherits
	// implement.max_rounds.
	MaxRounds int `toml:"max_rounds"`
	// Verify configures the gate that runs on the whole change after the last
	// phase.
	Verify VerifyConfig `toml:"verify"`
	// Ship is the ordered recipe an approved run follows to leave its branch.
	Ship []string `toml:"ship"`
}

// validate checks a RiskFinalConfig's round budget, verify gate, and ship
// recipe.
func (f RiskFinalConfig) validate(prefix string) error {
	if f.MaxRounds < 0 {
		return fmt.Errorf("%s.max_rounds must not be negative", prefix)
	}
	if err := f.Verify.validate(prefix+".verify", true); err != nil {
		return err
	}
	if err := ValidateShip(f.Ship); err != nil {
		return fmt.Errorf("%s.ship %w", prefix, err)
	}
	return nil
}

// ProfileConfig is one named set of run settings. Its keys mirror the run
// settings in [implement].
type ProfileConfig struct {
	Worker          string       `toml:"worker"`
	Reviewers       []string     `toml:"reviewers"`
	Pair            string       `toml:"pair"`
	MaxRounds       int          `toml:"max_rounds"`
	ReviewerSession string       `toml:"reviewer_session"`
	ReviewCadence   string       `toml:"review_cadence"`
	Teams           int          `toml:"teams"`
	RequireChecks   bool         `toml:"require_checks"`
	ReviewContext   []string     `toml:"review_context"`
	ReviewGenerated []string     `toml:"review_generated"`
	Prompts         PromptConfig `toml:"prompts"`
	Final           FinalConfig  `toml:"final"`
}

// VerifyConfig is one gate: every fixing check in config order, then the
// reading checks.
type VerifyConfig struct {
	// Checks are the commands the gate runs and reports on.
	Checks []CheckConfig `json:"checks,omitempty" toml:"checks"`
	// MaxFails is how many gate failures in a row the run allows before it
	// stops. A final gate with zero inherits implement.verify.max_fails.
	MaxFails int `json:"max_fails" toml:"max_fails"`
	// Parallel runs independent reading checks at the same time.
	Parallel bool `json:"parallel" toml:"parallel"`
	// AutoFix prepends the built-in gv-fix check that runs `good-vibes fix`
	// before the configured checks. A final gate also needs
	// implement.verify.auto_fix on. A check the project names gv-fix keeps its
	// own.
	AutoFix bool `json:"auto_fix" toml:"auto_fix"`
	// Env pins environment variables for every check command in this gate.
	// They are applied after the run's env profile, so a value here wins.
	Env map[string]string `json:"env,omitempty" toml:"env"`
}

// CheckConfig is one named command in a gate.
type CheckConfig struct {
	// Name identifies the check in logs, feedback, and summaries.
	Name string `json:"name" toml:"name"`
	// Run is the full command the gate runs.
	Run string `json:"run" toml:"run"`
	// Quick is a narrower command shown to the worker for fast feedback. The
	// binary never runs it.
	Quick string `json:"quick,omitempty" toml:"quick"`
	// Paths are doublestar patterns the check depends on. When no changed
	// path matches, the gate skips the check. Empty means it always runs.
	// A fixing check's patterns must also cover every file it may write.
	Paths []string `json:"paths,omitempty" toml:"paths"`
	// Fix marks a check whose command may rewrite files. The gate runs every
	// fixing check before the reading checks, one at a time in config order.
	Fix bool `json:"fix,omitempty" toml:"fix"`
	// Fresh is the command that runs the check with every tool cache ignored.
	// It is valid only in the final gate. When set, the check opts into the
	// fresh-once rule: the first final attempt in a process, or the first after
	// FreshPaths moves, runs this command; later attempts trust the pass while
	// the check's inputs stay put. Leaving Fresh empty keeps the check always
	// fresh. Setting it equal to Run opts into exact-input reuse only.
	Fresh string `json:"fresh,omitempty" toml:"fresh"`
	// FreshPaths are doublestar patterns for inputs the tool's cache cannot see.
	// A change to a matching file runs Fresh again. It needs Fresh, and empty
	// means only the first attempt in a process runs fresh.
	FreshPaths []string `json:"fresh_paths,omitempty" toml:"fresh_paths"`
}

// UnmarshalJSON accepts the legacy JSON shape as well as the table. Runs from
// before the gate became a table saved a bare command list. TOML keeps
// rejecting that list, because config validation owns the migration message;
// this path only lets old run records load.
func (v *VerifyConfig) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		type plain VerifyConfig
		return json.Unmarshal(data, (*plain)(v))
	}
	var commands []string
	if err := json.Unmarshal(trimmed, &commands); err != nil {
		return err
	}
	legacy := VerifyConfig{MaxFails: 5, Parallel: true}
	for i, command := range commands {
		legacy.Checks = append(legacy.Checks, CheckConfig{
			Name: fmt.Sprintf("check-%d", i+1),
			Run:  command,
		})
	}
	*v = legacy
	return nil
}

// Empty reports whether the gate has nothing to do.
func (v VerifyConfig) Empty() bool {
	return len(v.Checks) == 0
}

// Commands returns the full check commands in order.
func (v VerifyConfig) Commands() []string {
	commands := make([]string, 0, len(v.Checks))
	for _, check := range v.Checks {
		commands = append(commands, check.Run)
	}
	return commands
}

// Clone copies a gate config, including its slices.
func (v VerifyConfig) Clone() VerifyConfig {
	clone := VerifyConfig{
		MaxFails: v.MaxFails,
		Parallel: v.Parallel,
		AutoFix:  v.AutoFix,
	}
	if len(v.Env) > 0 {
		clone.Env = make(map[string]string, len(v.Env))
		maps.Copy(clone.Env, v.Env)
	}
	for _, check := range v.Checks {
		clone.Checks = append(clone.Checks, CheckConfig{
			Name:       check.Name,
			Run:        check.Run,
			Quick:      check.Quick,
			Paths:      append([]string(nil), check.Paths...),
			Fix:        check.Fix,
			Fresh:      check.Fresh,
			FreshPaths: append([]string(nil), check.FreshPaths...),
		})
	}
	return clone
}

// FinalConfig controls the gate that runs once after the last phase. Its
// verify commands run on the whole change, its reviewers check the whole diff,
// and its worker fixes what they report. The gate is off when verify and
// reviewers are both empty.
type FinalConfig struct {
	// Verify configures the gate that runs on the whole change after the last
	// phase.
	Verify VerifyConfig `toml:"verify"`
	// Worker is the final gate's worker role. Empty inherits the last phase's
	// worker.
	Worker string `toml:"worker"`
	// Reviewers are the final gate's reviewer roles. Empty means no final
	// review. Each one inherits the final worker's harness unless it names one.
	Reviewers []string `toml:"reviewers"`
	// DocsPass runs one docs-only review turn after the code reviewers. It
	// judges the docs whose coverage the run diff touched. False leaves doc
	// verdicts to a custom final reviewer template that renders .ImpactDocs.
	DocsPass bool `toml:"docs_pass"`
	// MaxRounds bounds fix rounds in the gate. Zero inherits
	// implement.max_rounds.
	MaxRounds int `toml:"max_rounds"`
	// BlockingAfter is the last review round in which every finding blocks.
	// After it, only LateBlocking categories keep the gate open; the rest become
	// follow-ups. A finding without a readable category always blocks.
	BlockingAfter int `toml:"blocking_after"`
	// LateBlocking names the finding categories that still block after
	// BlockingAfter.
	LateBlocking []string `toml:"late_blocking"`
	// Effort is the fallback reasoning level for final reviewers whose role
	// names no effort. Claude passes it as --effort, an OpenCode batch turn
	// adds it to --model as a variant, and the generic template expands
	// {effort}; Antigravity uses its effort-encoded model slug.
	Effort string `toml:"effort"`
	// Ship is the ordered recipe an approved run follows to leave its branch:
	// ask, sign, merge, checkout, push, or pr. An empty recipe keeps the
	// branch. A nil recipe uses the default, ["ask"].
	Ship []string `toml:"ship"`
}

// PromptConfig names replacement prompt templates. An empty value uses the
// embedded default.
type PromptConfig struct {
	Reviewer        string `toml:"reviewer"`
	HandoffReviewer string `toml:"handoff_reviewer"`
	FinalWorker     string `toml:"final_worker"`
	FinalReviewer   string `toml:"final_reviewer"`
	Closeout        string `toml:"closeout"`
}

// CloseoutConfig controls the close-out turn an orchestrated run runs after
// the final gate. The turn writes changes/<slug>/closeout.md.
type CloseoutConfig struct {
	// Enabled turns the close-out turn on.
	Enabled bool `toml:"enabled"`
	// Worker is the role that writes the close-out: harness, harness:tier, or
	// harness@model. Empty uses the final gate's worker.
	Worker string `toml:"worker"`
	// AutoClose folds a written close-out into the decision ADR and removes
	// the change folder before landing.
	AutoClose bool `toml:"auto_close"`
}

// Implement styles. A session is one interactive harness. An orchestrated run
// starts a worker and reviewer loop in a worktree.
const (
	StyleSession      = "session"
	StyleOrchestrated = "orchestrated"
)

// Review cadences decide when a phase's reviewers run. Change reviews once
// after the last phase against the whole diff; phase reviews at each phase
// boundary; task reviews after every task.
const (
	CadenceChange = "change"
	CadencePhase  = "phase"
	CadenceTask   = "task"
)

// Commit modes for a run. Checkpoint writes hidden refs only; unsigned and sign
// also write a real commit per task; none writes neither.
const (
	CommitCheckpoint = "checkpoint"
	CommitUnsigned   = "unsigned"
	CommitSign       = "sign"
	CommitNone       = "none"
)

// Ship steps for the end of a run. Ask opens the landing screen and must be the
// only step. Sign replays the branch signed and must come first. Merge
// fast-forwards the base branch in the main checkout, checkout switches to the
// run branch, push pushes the base branch after merge, and pr pushes the run
// branch and opens or updates its pull request. An empty recipe keeps the
// branch.
const (
	ShipAsk      = "ask"
	ShipSign     = "sign"
	ShipMerge    = "merge"
	ShipCheckout = "checkout"
	ShipPush     = "push"
	ShipPR       = "pr"
)

// Legacy landing modes, saved by runs from before implement.final.ship. A
// saved land reads as a one-step recipe so resuming an old run keeps its
// behavior. None reads as an empty recipe, which keeps the branch.
const (
	LandAsk      = "ask"
	LandMerge    = "merge"
	LandCheckout = "checkout"
	LandPR       = "pr"
	LandNone     = "none"
)

// DefaultShip is the recipe a config with no ship value uses.
func DefaultShip() []string {
	return []string{ShipAsk}
}

// LegacyShip maps a saved landing mode to the recipe it means. An unknown mode
// comes back as a one-step recipe so the value stays visible to a later reader.
func LegacyShip(land string) []string {
	switch land {
	case LandNone:
		return []string{}
	case LandAsk:
		return []string{ShipAsk}
	case LandMerge:
		return []string{ShipMerge}
	case LandCheckout:
		return []string{ShipCheckout}
	case LandPR:
		return []string{ShipPR}
	default:
		return []string{land}
	}
}

// ValidateShip rejects a recipe that cannot run. Ask must be alone, sign must
// come first, push must follow merge, and a recipe may pick at most one of
// merge, checkout, and pr.
func ValidateShip(steps []string) error {
	seen := make(map[string]bool, len(steps))
	landing := 0
	for i, step := range steps {
		switch step {
		case ShipAsk, ShipSign, ShipMerge, ShipCheckout, ShipPush, ShipPR:
		default:
			return fmt.Errorf(
				"must use %s, %s, %s, %s, %s, or %s, got %q",
				ShipAsk,
				ShipSign,
				ShipMerge,
				ShipCheckout,
				ShipPush,
				ShipPR,
				step,
			)
		}
		if seen[step] {
			return fmt.Errorf("lists %s twice", step)
		}
		seen[step] = true
		switch step {
		case ShipAsk:
			if len(steps) > 1 {
				return errors.New("ask must be the only step")
			}
		case ShipSign:
			if i != 0 {
				return errors.New("sign must come first")
			}
		case ShipMerge, ShipCheckout, ShipPR:
			landing++
		case ShipPush:
			if !seen[ShipMerge] {
				return errors.New("push must come after merge")
			}
		}
	}
	if landing > 1 {
		return errors.New("use at most one of merge, checkout, or pr")
	}
	return nil
}

// Runners decide how a harness turn runs.
const (
	// RunnerAuto picks herdr inside the desktop app with setup on, else
	// headless. The CLI resolves it before a run starts.
	RunnerAuto = "auto"
	// RunnerHeadless spawns a child process per turn.
	RunnerHeadless = "headless"
	// RunnerHerdr runs each agent in a Herdr pane.
	RunnerHerdr = "herdr"
)

// Herdr split directions for new agent panes.
const (
	HerdrSplitRight = "right"
	HerdrSplitDown  = "down"
)

// Herdr app setup modes. Ask offers the native setup once inside the app, on
// keeps it installed and current, and off never asks.
const (
	HerdrAppAsk = "ask"
	HerdrAppOn  = "on"
	HerdrAppOff = "off"
)

// UI modes for the implement flow.
const (
	// UIAuto shows the dashboard on a terminal and plain output otherwise.
	UIAuto = "auto"
	// UIDashboard always shows the live agent dashboard.
	UIDashboard = "dashboard"
	// UIPlain streams plain lines and harness output.
	UIPlain = "plain"
)

// HarnessConfig holds per-harness settings. Tiers map abstract tier names to
// models. Command is the argv template for the generic adapter, and
// ReadOnlyAgent names the agent an opencode reviewer uses. Ignore hides model
// ids from discovery and the pickers.
type HarnessConfig struct {
	Command       []string          `toml:"command"`
	Tiers         map[string]string `toml:"tiers"`
	ReadOnlyAgent string            `toml:"readonly_agent"`
	Ignore        []string          `toml:"ignore"`
}

// ChangeConfig controls where changes live and how run branches are named.
type ChangeConfig struct {
	Dir          string `toml:"dir"`
	BranchPrefix string `toml:"branch_prefix"`
}

// FlowConfig controls the gates applied to every change.
type FlowConfig struct {
	RequireAccept bool `toml:"require_accept"`
}

// DocsConfig controls the docs tree. Types map a doc type name to its folder.
// Areas group decision docs under one declared name. HighLevel maps a doc type
// name to one single file outside the docs tree. Generated maps a region name to
// the command that produces its body.
type DocsConfig struct {
	Root      string                  `toml:"root"`
	Nav       string                  `toml:"nav"`
	Lint      LintConfig              `toml:"lint"`
	Names     NamesConfig             `toml:"names"`
	Types     map[string]DocType      `toml:"types"`
	Areas     map[string]Area         `toml:"areas"`
	HighLevel map[string]HighLevelDoc `toml:"high_level"`
	Generated map[string]Generated    `toml:"generated"`
	Fences    map[string]FenceCheck   `toml:"fences"`
	Coverage  CoverageConfig          `toml:"coverage"`
}

// Area is one ADR area declared under [docs.areas.<name>]. The name is the slug
// a decision doc carries in its area field, and the summary is the one sentence
// the decisions map shows for it.
type Area struct {
	Summary string `toml:"summary"`
}

// CoverageConfig controls the coverage report. Ignore lists directory globs
// the report skips, such as test fixtures and vendored code.
type CoverageConfig struct {
	// Ignore holds project-relative directory globs the report skips. An empty
	// list uses DefaultCoverageIgnores.
	Ignore []string `toml:"ignore"`
}

// DefaultCoverageIgnores are the directory globs the coverage report skips when
// docs.coverage.ignore is not set.
var DefaultCoverageIgnores = []string{
	"**/testdata",
	"**/testdata/**",
	"vendor/**",
	"node_modules/**",
}

// Ignores returns the globs the coverage report skips. An explicit list
// replaces the default, so repeat a default glob to keep it.
func (c CoverageConfig) Ignores() []string {
	if len(c.Ignore) > 0 {
		return c.Ignore
	}
	return DefaultCoverageIgnores
}

// NamesConfig controls the checks on names in doc code spans. Exclude skips
// whole docs. PathIgnore skips paths that exist only at run time. Vocab maps a
// vocabulary name to the command that lists its valid names.
type NamesConfig struct {
	// Exclude holds project-relative globs whose docs the name rules skip.
	Exclude []string `toml:"exclude"`
	// PathIgnore holds project-relative globs the path rule never checks.
	// Empty uses PathIgnores' default: the change folder and .good-vibes/.
	PathIgnore []string `toml:"path_ignore"`
	// Vocab maps a vocabulary name to one regex, one list command, and how a
	// found name is matched against the list.
	Vocab map[string]Vocab `toml:"vocab"`
}

// Vocab configures one name vocabulary. A code span the pattern matches must
// name something the list command prints.
type Vocab struct {
	// Pattern is an anchored regex. Its first capture group, or the whole
	// match, is the name to look up.
	Pattern string `toml:"pattern"`
	// List is an argv, not a shell string, run from the project root. Its
	// stdout holds one valid name per line.
	List []string `toml:"list"`
	// Match is exact or prefix. An empty value is exact. Prefix also accepts a
	// listed name followed by its arguments at a word boundary.
	Match string `toml:"match"`
	// Timeout bounds one list run. Empty means DefaultVocabTimeout.
	Timeout string `toml:"timeout"`
}

// Vocab match modes.
const (
	VocabMatchExact  = "exact"
	VocabMatchPrefix = "prefix"
)

// DefaultVocabTimeout bounds one vocabulary list command.
const DefaultVocabTimeout = 60 * time.Second

// MatchMode returns the configured match mode, falling back to exact. Load
// validates the value first.
func (v Vocab) MatchMode() string {
	if v.Match == "" {
		return VocabMatchExact
	}
	return v.Match
}

// TimeoutDuration returns the timeout, falling back to the default for an unset
// or invalid value. Load validates the value first.
func (v Vocab) TimeoutDuration() time.Duration {
	if v.Timeout == "" {
		return DefaultVocabTimeout
	}
	parsed, err := time.ParseDuration(v.Timeout)
	if err != nil || parsed <= 0 {
		return DefaultVocabTimeout
	}
	return parsed
}

// SortedVocabNames returns vocabulary names in sorted order. The vocab rule
// checks a span against the first pattern that matches, so this order is the
// rule's one definition.
func SortedVocabNames(vocab map[string]Vocab) []string {
	names := make([]string, 0, len(vocab))
	for name := range vocab {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// PathIgnores returns the globs the path rule skips. An empty PathIgnore uses
// the change folder, taken from change.dir, and the run state folder.
func (n NamesConfig) PathIgnores(changeDir string) []string {
	if len(n.PathIgnore) > 0 {
		return n.PathIgnore
	}
	dir := path.Clean(filepath.ToSlash(strings.TrimSpace(changeDir)))
	if dir == "" || dir == "." || dir == "/" || dir == ".." || strings.HasPrefix(dir, "../") {
		dir = "changes"
	}
	return []string{dir + "/**", ".good-vibes/**"}
}

// Generated configures one generated doc region. The region is a pair of HTML
// comment markers in a doc; the command's stdout replaces the text between
// them.
type Generated struct {
	// Run is an argv, not a shell string, run from the project root.
	Run []string `toml:"run"`
	// Timeout bounds one run. Empty means DefaultGeneratedTimeout.
	Timeout string `toml:"timeout"`
}

// DefaultGeneratedTimeout bounds one generated region command. It is longer
// than a ticket fetch because a generator may compile code first.
const DefaultGeneratedTimeout = 60 * time.Second

// generatedNamePattern matches the name in a region marker and its config
// table. Lowercase keeps markers and TOML tables easy to type.
var generatedNamePattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// areaNamePattern matches an area name in a docs.areas table and in a decision
// doc's area field. An area name is a slug, as a doc type folder is.
var areaNamePattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// ValidAreaName reports whether name can be an ADR area.
func ValidAreaName(name string) bool {
	return areaNamePattern.MatchString(name)
}

// ValidGeneratedName reports whether a name can be a generated region and a
// docs.generated table. It is the one copy of the grammar that markers, config,
// and the generated package share.
func ValidGeneratedName(name string) bool {
	return generatedNamePattern.MatchString(name)
}

// TimeoutDuration returns the timeout, falling back to the default for an unset
// or invalid value. Load validates the value first.
func (g Generated) TimeoutDuration() time.Duration {
	if g.Timeout == "" {
		return DefaultGeneratedTimeout
	}
	parsed, err := time.ParseDuration(g.Timeout)
	if err != nil || parsed <= 0 {
		return DefaultGeneratedTimeout
	}
	return parsed
}

// FenceCheck configures the check for one fence language. A doc fence in that
// language is sent to the command on stdin, and a non-zero exit fails it.
type FenceCheck struct {
	// Check is an argv, not a shell string, run from the project root. It
	// reads one sample on stdin and exits non-zero to fail it.
	Check []string `toml:"check"`
	// Timeout bounds one check run. Empty means DefaultFenceTimeout.
	Timeout string `toml:"timeout"`
}

// DefaultFenceTimeout bounds one fence check run.
const DefaultFenceTimeout = 60 * time.Second

// fenceLangPattern matches the language key in a docs.fences table and the rule
// it reports as. Digits and punctuation suit real fence languages such as c++.
var fenceLangPattern = regexp.MustCompile(`^[a-z0-9_+-]+$`)

// ValidFenceLang reports whether a name can be a docs.fences language and a
// rule suffix.
func ValidFenceLang(name string) bool {
	return fenceLangPattern.MatchString(name)
}

// TimeoutDuration returns the timeout, falling back to the default for an unset
// or invalid value. Load validates the value first.
func (f FenceCheck) TimeoutDuration() time.Duration {
	if f.Timeout == "" {
		return DefaultFenceTimeout
	}
	parsed, err := time.ParseDuration(f.Timeout)
	if err != nil || parsed <= 0 {
		return DefaultFenceTimeout
	}
	return parsed
}

// HighLevelDoc is one single-file doc outside the docs tree, such as an
// architecture doc or a glossary. Its table name is also its doc type.
type HighLevelDoc struct {
	// Path is the project-relative file. Empty turns the doc off.
	Path string `toml:"path"`
	// Template names an embedded starter file.
	Template string `toml:"template"`
	// RequiredSections must each exist as a level-two heading.
	RequiredSections []string `toml:"required_sections"`
	// DiagramSections must each hold at least one Mermaid code fence.
	DiagramSections []string `toml:"diagram_sections"`
	// MaxProseLines caps the visible prose lines under one heading. Headings,
	// code fences, HTML comments, generated regions, and indented code do not
	// count. Zero means no cap.
	MaxProseLines int `toml:"max_prose_lines"`
	// MaxProseWords caps the visible prose words across the whole doc. It
	// counts the same text as MaxProseLines, so headings, code fences, HTML
	// comments, generated regions, and indented code do not count. Zero means
	// no cap.
	MaxProseWords int `toml:"max_prose_words"`
	// MaxEntryWords caps the words in one entry's definition when Guard is
	// entries. The _Avoid:_ line does not count. Zero means no cap.
	MaxEntryWords int `toml:"max_entry_words"`
	// Guard is file, entries, or off. It decides what protects the doc.
	Guard string `toml:"guard"`
}

// Guard levels for a high-level doc. File guards every edit, entries guards
// only changed or removed entries, and off guards nothing.
const (
	GuardFile    = "file"
	GuardEntries = "entries"
	GuardOff     = "off"
)

// LintConfig sets how strictly docs are checked. Values are off, warn, or
// error. Changed docs are checked harder than docs this change did not touch.
type LintConfig struct {
	Existing string `toml:"existing"`
	Changed  string `toml:"changed"`
	// SummaryMax caps a doc summary's length in characters. Zero turns the cap
	// off.
	SummaryMax int `toml:"summary_max"`
	// SummaryMin is the length floor a doc summary should reach in characters.
	// Lint warns under it, and zero turns the warning off.
	SummaryMin int `toml:"summary_min"`
	// AreaMaxLive caps the live ADRs one declared area should hold. Lint warns
	// once per area over it. Zero turns the cap off.
	AreaMaxLive int `toml:"area_max_live"`
	// CoversOverlap sets the lint level for overlapping covers entries across
	// docs: off, warn, or error.
	CoversOverlap string `toml:"covers_overlap"`
	// RootDocs sets the lint level for top-level Markdown files outside the
	// docs root and high-level docs: off, warn, or error.
	RootDocs string `toml:"root_docs"`
	// RootDocIgnore lists doublestar globs for top-level Markdown files the
	// root-doc rule skips.
	RootDocIgnore []string `toml:"root_doc_ignore"`
}

// DocType is one kind of doc, for example a runbook.
type DocType struct {
	Dir              string   `toml:"dir"`
	RequiredSections []string `toml:"required_sections"`
	Template         string   `toml:"template"`
	// MaxLines caps body lines outside generated region bodies. Zero means no
	// cap.
	MaxLines int `toml:"max_lines"`
	// MaxSpansPer100Lines caps code spans per 100 written lines. A doc shorter
	// than 100 lines counts as 100. Zero means no cap.
	MaxSpansPer100Lines int `toml:"max_spans_per_100_lines"`
	// AllowedFences lists the fence languages a doc may use. Empty allows any,
	// and a bare fence counts as text.
	AllowedFences []string `toml:"allowed_fences"`
	// DiagramSections must each hold at least one Mermaid code fence, as for a
	// high-level doc. Empty requires none.
	DiagramSections []string `toml:"diagram_sections"`
	// OwnMap lists the type in its own <dir>/llms.txt instead of the main map.
	// The main map holds one link to it.
	OwnMap bool `toml:"own_map"`
	// GenerateFirst marks a type whose docs should come from a generator. A
	// hand-written doc with no generated region warns, and may record why in
	// its handwritten front matter.
	GenerateFirst bool `toml:"generate_first"`
}

// Layer names a source of configuration values, lowest precedence first.
type Layer string

// Origin names the layer that supplied a value and, for env and file layers,
// the specific variable or file.
type Origin struct {
	Layer Layer
	File  string
}

// Options selects where configuration is read from.
type Options struct {
	// Dir is the project root. Empty means the current directory.
	Dir string
	// LocalDir overrides where the local layer is read from. Empty reads it
	// from Dir. A run worktree sets it to the main checkout's project root so
	// a worker's verify sees the local file the gate already read.
	LocalDir string
	// UserConfigPath overrides the per-user config file. Empty uses the
	// platform config directory: ~/.config on macOS and Linux, %AppData% on
	// Windows.
	UserConfigPath string
	// Environ holds KEY=VALUE entries, usually os.Environ(). Nil reads nothing.
	Environ []string
	// Flags holds dotted setting names to values, applied last.
	Flags map[string]string
	// Profile overlays implement.profiles.<name> after files and env. Empty
	// uses implement.profile.
	Profile string
}

// Loaded is a merged config plus where each value came from.
type Loaded struct {
	Config  Config
	Origins map[string]Origin
	// ListOrigins holds one origin per resolved entry for a list whose entries
	// can come from different layers, such as implement.review_context.
	ListOrigins map[string][]Origin
	// Values holds the merged leaves by dotted key, before typed decoding.
	Values map[string]any
}

// ChecksFrom returns the distinct origins of the configured gate checks, one
// per non-empty gate list, with the verify gate first. A list supplied by a
// profile reports the profile. A final check a risk overlay adds reports the
// file the overlay came from.
func (l Loaded) ChecksFrom() []Origin {
	var origins []Origin
	seen := map[Origin]bool{}
	add := func(origin Origin) {
		if seen[origin] {
			return
		}
		seen[origin] = true
		origins = append(origins, origin)
	}
	if !l.Config.Implement.Verify.Empty() {
		if origin, ok := l.Origins["implement.verify.checks"]; ok {
			add(origin)
		}
	}
	if !l.Config.Implement.Final.Verify.Empty() {
		if origin, ok := l.Origins["implement.final.verify.checks"]; ok {
			add(origin)
		} else {
			// A risk overlay replaces the final checks and keeps its origin
			// under implement.risk.<level>.final.verify.checks.
			keys := make([]string, 0, len(l.Origins))
			for key := range l.Origins {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				if strings.HasPrefix(key, "implement.risk.") &&
					strings.HasSuffix(key, ".final.verify.checks") {
					add(l.Origins[key])
				}
			}
		}
	}
	return origins
}

// ChecksFromText names where the gate checks came from for --print and the
// start screen. The first origin's layer prefixes the line, so a single local
// file reads "checks from local: good-vibes.local.toml". A config with no gate
// check reads "checks none".
func (l Loaded) ChecksFromText() string {
	origins := l.ChecksFrom()
	if len(origins) == 0 {
		return "checks none"
	}
	first := origins[0]
	parts := make([]string, 0, len(origins))
	if first.File != "" {
		parts = append(parts, first.File)
	} else {
		parts = append(parts, string(first.Layer))
	}
	for _, origin := range origins[1:] {
		parts = append(parts, origin.String())
	}
	return "checks from " + string(first.Layer) + ": " + strings.Join(parts, ", ")
}

// source is one layer's flattened values and the origin to report for them.
type source struct {
	def     Origin
	values  map[string]any
	origins map[string]Origin
	// listOrigins holds one origin per entry for a list built from more than
	// one layer, such as a profile's review_context.
	listOrigins map[string][]Origin
}

// Config file names read from a project root.
const (
	ProjectFile = "good-vibes.toml"
	LocalFile   = "good-vibes.local.toml"

	envPrefix = "GOOD_VIBES_"
)

// HasProjectFile reports whether dir holds a project config file.
func HasProjectFile(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ProjectFile))
	return err == nil && !info.IsDir()
}

// Layer values, lowest precedence first.
const (
	LayerDefault Layer = "default"
	LayerUser    Layer = "user"
	LayerProject Layer = "project"
	LayerLocal   Layer = "local"
	LayerEnv     Layer = "env"
	LayerProfile Layer = "profile"
	LayerFlag    Layer = "flag"
)

//go:embed defaults.toml
var defaultTOML []byte

// String renders the origin for humans.
func (o Origin) String() string {
	if o.File == "" {
		return string(o.Layer)
	}
	return string(o.Layer) + ": " + o.File
}

// originFor returns the origin of one key, falling back to the layer default.
func (s source) originFor(key string) Origin {
	if o, ok := s.origins[key]; ok {
		return o
	}
	return s.def
}

// DefaultUserPath returns the per-user config file path. The file may not exist.
func DefaultUserPath() (string, error) {
	dir, err := userConfigDir()
	if err != nil {
		return "", fmt.Errorf("find user config dir: %w", err)
	}
	return filepath.Join(dir, "good-vibes", "config.toml"), nil
}

// userConfigDir returns the platform config directory. macOS uses ~/.config
// instead of Application Support so the path matches the docs and the
// convention terminal users expect. Linux already returns ~/.config, and
// Windows keeps %AppData%.
func userConfigDir() (string, error) {
	if runtime.GOOS == "darwin" {
		if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
			return dir, nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".config"), nil
	}
	return os.UserConfigDir()
}

// Load reads every configured layer and returns the merged config. Missing
// files are skipped; unreadable files, unknown settings, and values of the
// wrong type are errors.
func Load(opts Options) (Loaded, error) {
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return Loaded{}, fmt.Errorf("resolve project dir: %w", err)
	}
	localDir := absDir
	if opts.LocalDir != "" {
		localDir, err = filepath.Abs(opts.LocalDir)
		if err != nil {
			return Loaded{}, fmt.Errorf("resolve local config dir: %w", err)
		}
	}

	defaults, err := parseTOML(defaultTOML, "embedded defaults")
	if err != nil {
		return Loaded{}, err
	}
	sources := []source{{def: Origin{Layer: LayerDefault}, values: defaults}}

	userPath := opts.UserConfigPath
	if userPath == "" {
		userPath, err = DefaultUserPath()
		if err != nil {
			return Loaded{}, err
		}
	}
	files := []struct {
		layer Layer
		path  string
		// base labels the path in an origin. The local layer uses its own
		// folder so a run worktree still reports the file by name.
		base string
	}{
		{LayerUser, userPath, absDir},
		{LayerProject, filepath.Join(absDir, ProjectFile), absDir},
		{LayerLocal, filepath.Join(localDir, LocalFile), localDir},
	}
	for _, f := range files {
		s, ok, err := fileSource(f.layer, f.path, f.base)
		if err != nil {
			return Loaded{}, err
		}
		if ok {
			sources = append(sources, s)
		}
	}

	env := envSource(opts.Environ)
	sources = append(sources, env)

	patterns, err := allowedKeys()
	if err != nil {
		return Loaded{}, err
	}
	base, err := merge(sources, patterns)
	if err != nil {
		return Loaded{}, err
	}

	profile := strings.TrimSpace(opts.Profile)
	explicitProfile := profile != ""
	if profile == "" {
		if selected, ok := base.values["implement.profile"].(string); ok {
			profile = strings.TrimSpace(selected)
		}
	}
	if profile != "" {
		overlay, err := profileSource(base.values, base.listOrigins, profile)
		if err != nil {
			return Loaded{}, err
		}
		if explicitProfile {
			// The option names the effective profile even when the config
			// file names a different one.
			overlay.values["implement.profile"] = profile
			overlay.origins["implement.profile"] = Origin{Layer: LayerProfile, File: profile}
		}
		sources = append(sources, overlay)
	}

	if len(opts.Flags) > 0 {
		sources = append(sources, flagSource(opts.Flags))
	}

	result, err := merge(sources, patterns)
	if err != nil {
		return Loaded{}, err
	}
	cfg, err := finalize(result.values)
	if err != nil {
		return Loaded{}, err
	}
	return Loaded{
		Config:      cfg,
		Origins:     result.origins,
		ListOrigins: result.listOrigins,
		Values:      result.values,
	}, nil
}

// Defaults returns the embedded default config alone. It applies no user,
// project, local, environment, profile, or flag layer, so a generator can render
// the baseline settings every repo starts from.
func Defaults() (Config, error) {
	defaults, err := parseTOML(defaultTOML, "embedded defaults")
	if err != nil {
		return Config{}, err
	}
	patterns, err := allowedKeys()
	if err != nil {
		return Config{}, err
	}
	flat, err := merge([]source{{def: Origin{Layer: LayerDefault}, values: defaults}}, patterns)
	if err != nil {
		return Config{}, err
	}
	return finalize(flat.values)
}

// LoadLayer loads the embedded defaults with one extra TOML layer. It reads no
// user file, project file, or environment variable, so the same bytes produce
// the same result on every machine. The layer goes through the same allow-list,
// decode, and validation as Load. A TOML syntax error renders as
// "line N: reason" with the layer's own line, so a doc sample can report the
// line a reader sees.
func LoadLayer(data []byte, label string) (Config, error) {
	defaults, err := parseTOML(defaultTOML, "embedded defaults")
	if err != nil {
		return Config{}, err
	}
	layer, err := parseTOML(data, label)
	if err != nil {
		if decodeErr, ok := errors.AsType[*toml.DecodeError](err); ok {
			line, _ := decodeErr.Position()
			return Config{}, &layerSyntaxError{
				line:   line,
				reason: strings.TrimPrefix(decodeErr.Error(), "toml: "),
			}
		}
		return Config{}, err
	}
	patterns, err := allowedKeys()
	if err != nil {
		return Config{}, err
	}
	flat, err := merge([]source{
		{def: Origin{Layer: LayerDefault}, values: defaults},
		{def: Origin{Layer: LayerProject, File: label}, values: layer},
	}, patterns)
	if err != nil {
		return Config{}, err
	}
	return finalize(flat.values)
}

// layerSyntaxError is a syntax error in one config layer. The line is the
// layer's own line, so a doc sample reports the line a reader sees rather than
// a line of the merged config.
type layerSyntaxError struct {
	line   int
	reason string
}

func (e *layerSyntaxError) Error() string {
	return fmt.Sprintf("line %d: %s", e.line, e.reason)
}

// finalize decodes merged values, fills the defaults that depend on other
// settings, and validates the result.
func finalize(flat map[string]any) (Config, error) {
	cfg, err := decode(flat)
	if err != nil {
		return Config{}, err
	}
	if cfg.Implement.Final.Verify.MaxFails == 0 {
		cfg.Implement.Final.Verify.MaxFails = cfg.Implement.Verify.MaxFails
	}
	cfg.applyTicketDefaults()
	cfg.applyHighLevelDefaults()
	cfg.applyLensDefaults()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// fileSource reads one TOML file into a source. A missing file is not an error.
func fileSource(layer Layer, path, projectDir string) (source, bool, error) {
	data, err := os.ReadFile(path) //nolint:gosec // config paths come from the project and user config dirs
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return source{}, false, nil
		}
		return source{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	label := displayPath(projectDir, path)
	values, err := parseTOML(data, label)
	if err != nil {
		return source{}, false, err
	}
	return source{def: Origin{Layer: layer, File: label}, values: values}, true, nil
}

// displayPath shortens paths inside the project root to a relative form.
func displayPath(projectDir, path string) string {
	rel, err := filepath.Rel(projectDir, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return path
	}
	return rel
}

// envSource reads GOOD_VIBES_* variables. A double underscore separates
// sections from keys, so GOOD_VIBES_FLOW__REQUIRE_ACCEPT sets flow.require_accept.
func envSource(environ []string) source {
	s := source{def: Origin{Layer: LayerEnv}, values: map[string]any{}, origins: map[string]Origin{}}
	for _, entry := range environ {
		name, raw, ok := strings.Cut(entry, "=")
		if !ok || !strings.HasPrefix(name, envPrefix) {
			continue
		}
		suffix := strings.TrimPrefix(name, envPrefix)
		if suffix == "" {
			continue
		}
		key := strings.ReplaceAll(strings.ToLower(suffix), "__", ".")
		s.values[key] = parseScalar(raw)
		s.origins[key] = Origin{Layer: LayerEnv, File: name}
	}
	return s
}

// flagSource turns key=value flag overrides into a source.
func flagSource(flags map[string]string) source {
	s := source{def: Origin{Layer: LayerFlag}, values: map[string]any{}, origins: map[string]Origin{}}
	for key, raw := range flags {
		key = strings.TrimSpace(key)
		s.values[key] = parseScalar(raw)
		s.origins[key] = Origin{Layer: LayerFlag, File: key}
	}
	return s
}

// profileSource turns implement.profiles.<name>.* into a layer of plain
// implement.* values. Profiles merge by key, so the source reads the merged
// values rather than one file. A profile's review_context keeps the origins of
// the entries it inherited from the list below.
func profileSource(flat map[string]any, listOrigins map[string][]Origin, name string) (source, error) {
	prefix := "implement.profiles." + name + "."
	values := map[string]any{}
	origins := map[string]Origin{}
	entryOrigins := map[string][]Origin{}
	for _, key := range sortedKeys(flat) {
		rest, ok := strings.CutPrefix(key, prefix)
		if !ok {
			continue
		}
		target := "implement." + rest
		values[target] = flat[key]
		origins[target] = Origin{Layer: LayerProfile, File: name}
		if list, ok := listOrigins[key]; ok {
			entryOrigins[target] = append([]Origin(nil), list...)
		}
	}
	if len(values) == 0 {
		known := profileNames(flat)
		if len(known) == 0 {
			return source{}, fmt.Errorf("unknown profile %q: no profiles are defined", name)
		}
		return source{}, fmt.Errorf(
			"unknown profile %q: known profiles are %s",
			name,
			strings.Join(known, ", "),
		)
	}
	return source{
		def:         Origin{Layer: LayerProfile, File: name},
		values:      values,
		origins:     origins,
		listOrigins: entryOrigins,
	}, nil
}

// profileNames lists every profile that has at least one key, sorted.
func profileNames(flat map[string]any) []string {
	seen := map[string]bool{}
	for key := range flat {
		rest, ok := strings.CutPrefix(key, "implement.profiles.")
		if !ok {
			continue
		}
		name, _, ok := strings.Cut(rest, ".")
		if !ok || name == "" {
			continue
		}
		seen[name] = true
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// parseScalar reads a string as an int, then a bool, then a TOML array, then
// the raw string. Arrays let repeatable flags such as --reviewer reach a
// list-valued setting through the flag layer.
func parseScalar(raw string) any {
	if i, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return i
	}
	if b, err := strconv.ParseBool(raw); err == nil {
		return b
	}
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "[") {
		var tree map[string]any
		if err := toml.Unmarshal([]byte("value = "+trimmed), &tree); err == nil {
			if list, ok := tree["value"].([]any); ok {
				return list
			}
		}
	}
	return raw
}

// parseTOML decodes a TOML document into flattened dotted keys.
func parseTOML(data []byte, label string) (map[string]any, error) {
	var tree map[string]any
	if err := toml.Unmarshal(data, &tree); err != nil {
		return nil, fmt.Errorf("parse %s: %w", label, err)
	}
	flat := map[string]any{}
	flatten("", tree, flat)
	return flat, nil
}

// flatten walks a decoded TOML value and records leaves under dotted keys.
func flatten(prefix string, value any, out map[string]any) {
	table, ok := value.(map[string]any)
	if !ok {
		if prefix != "" {
			out[prefix] = value
		}
		return
	}
	for key, child := range table {
		name := key
		if prefix != "" {
			name = prefix + "." + key
		}
		flatten(name, child, out)
	}
}

// merged holds the flattened result of applying sources in order.
type merged struct {
	values      map[string]any
	origins     map[string]Origin
	listOrigins map[string][]Origin
}

// merge applies sources in order and validates every key against the schema.
// A review_context list may name @inherit, which is replaced by the list the
// layers below resolved. A profile's review_context keeps its @inherit token
// until the profile overlays the plain list.
func merge(sources []source, patterns []string) (merged, error) {
	result := merged{
		values:      map[string]any{},
		origins:     map[string]Origin{},
		listOrigins: map[string][]Origin{},
	}
	for _, s := range sources {
		for _, key := range sortedKeys(s.values) {
			if removedRatingKey(key) {
				return merged{}, fmt.Errorf(
					"%s: %s moved to implement.pairs and implement.rating_pairs; "+
						"name a worker and reviewers in [implement.pairs.<name>] "+
						"and map the rating level in [implement.rating_pairs]",
					s.originFor(key),
					key,
				)
			}
			if !allowed(patterns, key) {
				switch {
				case strings.HasSuffix(key, ".final.land"):
					shipKey := strings.TrimSuffix(key, ".land") + ".ship"
					return merged{}, fmt.Errorf(
						"%s: %s was replaced by %s; set %s = [\"merge\"] (or [\"sign\", \"pr\"], "+
							"[\"checkout\"], or [] to keep the branch)",
						s.originFor(key),
						key,
						shipKey,
						shipKey,
					)
				case strings.HasSuffix(key, ".verify.fix"):
					return merged{}, fmt.Errorf(
						"%s: %s is no longer a gate setting; move each command into "+
							"[[%s.checks]] with a unique name, its run, and fix = true",
						s.originFor(key),
						key,
						strings.TrimSuffix(key, ".fix"),
					)
				case strings.HasSuffix(key, ".verify"):
					return merged{}, fmt.Errorf(
						"%s: %s is now a table; define named checks with [[%s.checks]] and "+
							"mark a command that may rewrite files with fix = true",
						s.originFor(key),
						key,
						key,
					)
				}
				return merged{}, fmt.Errorf("%s: unknown setting %q", s.originFor(key), key)
			}
			value, err := mergeReviewContext(&result, s, key, s.values[key])
			if err != nil {
				return merged{}, err
			}
			result.values[key] = value
			result.origins[key] = s.originFor(key)
		}
	}
	return result, nil
}

// mergeReviewContext resolves one layer of a review_context list. The plain
// list expands @inherit against the list resolved so far; a profile list keeps
// its @inherit token until the profile overlays the plain list. Any other key
// is returned unchanged.
func mergeReviewContext(result *merged, s source, key string, value any) (any, error) {
	switch {
	case key == "implement.review_context":
		resolved, entryOrigins, err := resolveReviewContext(
			key,
			value,
			s,
			inheritedReviewContext(*result),
		)
		if err != nil {
			return nil, err
		}
		if entryOrigins == nil {
			return value, nil
		}
		result.listOrigins[key] = entryOrigins
		return resolved, nil
	case isProfileReviewContext(key):
		entries, ok := StringList(value)
		if !ok {
			return value, nil
		}
		origin := reviewContextOrigin(s, key)
		if err := validateReviewContextEntries(origin, key, entries); err != nil {
			return nil, err
		}
		result.listOrigins[key] = listEntryOrigins(s, key, entries)
		return value, nil
	default:
		return value, nil
	}
}

// isProfileReviewContext reports whether key is a profile's review_context.
func isProfileReviewContext(key string) bool {
	_, ok := profileReviewContextName(key)
	return ok
}

// profileReviewContextName returns the profile name in a profile
// review_context key.
func profileReviewContextName(key string) (string, bool) {
	rest, ok := strings.CutPrefix(key, "implement.profiles.")
	if !ok {
		return "", false
	}
	name, ok := strings.CutSuffix(rest, ".review_context")
	if !ok || name == "" || strings.Contains(name, ".") {
		return "", false
	}
	return name, true
}

// reviewContextOrigin names the layer a review_context list belongs to. A
// profile's list reports the profile even when a file defined it, so an error
// points at the profile a person selects.
func reviewContextOrigin(s source, key string) Origin {
	if name, ok := profileReviewContextName(key); ok {
		return Origin{Layer: LayerProfile, File: name}
	}
	return s.originFor(key)
}

// inheritedList is a resolved review_context list and one origin per entry,
// ready to splice into a layer that names @inherit.
type inheritedList struct {
	entries []string
	origins []Origin
	set     bool
}

// inheritedReviewContext returns the review_context list resolved so far.
func inheritedReviewContext(result merged) inheritedList {
	entries, ok := StringList(result.values["implement.review_context"])
	if !ok {
		return inheritedList{}
	}
	origins := result.listOrigins["implement.review_context"]
	if len(origins) != len(entries) {
		origins = repeatOrigin(result.origins["implement.review_context"], len(entries))
	}
	return inheritedList{entries: entries, origins: origins, set: true}
}

// resolveReviewContext expands @inherit in one layer's review_context list. It
// returns the resolved list and one origin per entry. A non-list value is left
// alone so decoding reports the type error.
func resolveReviewContext(
	key string,
	value any,
	s source,
	inherited inheritedList,
) ([]string, []Origin, error) {
	entries, ok := StringList(value)
	if !ok {
		return nil, nil, nil
	}
	origin := s.originFor(key)
	if err := validateReviewContextEntries(origin, key, entries); err != nil {
		return nil, nil, err
	}
	entryOrigins := listEntryOrigins(s, key, entries)
	resolved := make([]string, 0, len(entries))
	origins := make([]Origin, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for i, raw := range entries {
		entry := strings.TrimSpace(raw)
		if entry == review.Inherit {
			if !inherited.set {
				return nil, nil, fmt.Errorf(
					"%s: %s lists @inherit but no lower layer sets a list to inherit",
					origin,
					key,
				)
			}
			for j, inheritedEntry := range inherited.entries {
				if seen[inheritedEntry] {
					return nil, nil, fmt.Errorf("%s: %s lists %q twice", origin, key, inheritedEntry)
				}
				seen[inheritedEntry] = true
				resolved = append(resolved, inheritedEntry)
				origins = append(origins, inherited.origins[j])
			}
			continue
		}
		if seen[entry] {
			return nil, nil, fmt.Errorf("%s: %s lists %q twice", origin, key, entry)
		}
		seen[entry] = true
		resolved = append(resolved, entry)
		origins = append(origins, entryOrigins[i])
	}
	return resolved, origins, nil
}

// validateReviewContextEntries rejects blank and repeated entries and an
// unknown @ entry. Both the plain and a profile list may name @inherit: the
// plain list expands it during merge, and a profile list keeps it until the
// profile overlays the plain list.
func validateReviewContextEntries(origin Origin, key string, entries []string) error {
	seen := make(map[string]bool, len(entries))
	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		switch {
		case entry == "":
			return fmt.Errorf("%s: %s must not contain an empty entry", origin, key)
		case strings.HasPrefix(entry, "@") && entry != review.Default && entry != review.Inherit:
			return fmt.Errorf(
				"%s: %s has unknown reserved entry %q; use @default, @inherit, or a file path",
				origin,
				key,
				entry,
			)
		}
		if seen[entry] {
			return fmt.Errorf("%s: %s lists %q twice", origin, key, entry)
		}
		seen[entry] = true
	}
	return nil
}

// listEntryOrigins returns one origin per entry. A source that built the list
// from several layers supplies per-entry origins; every other source reports
// its own origin for each entry.
func listEntryOrigins(s source, key string, entries []string) []Origin {
	if origins, ok := s.listOrigins[key]; ok && len(origins) == len(entries) {
		return append([]Origin(nil), origins...)
	}
	return repeatOrigin(s.originFor(key), len(entries))
}

// repeatOrigin returns count copies of one origin.
func repeatOrigin(origin Origin, count int) []Origin {
	origins := make([]Origin, count)
	for i := range origins {
		origins[i] = origin
	}
	return origins
}

// StringList reads a decoded TOML array of strings. A value of another type
// reports false so the caller can leave it for decoding to reject.
func StringList(value any) ([]string, bool) {
	switch list := value.(type) {
	case []string:
		return list, true
	case []any:
		entries := make([]string, 0, len(list))
		for _, item := range list {
			entry, ok := item.(string)
			if !ok {
				return nil, false
			}
			entries = append(entries, entry)
		}
		return entries, true
	default:
		return nil, false
	}
}

// removedRatingKey reports whether key was a per-level rating setting that a
// pair replaced. The keys are checked before the schema so the one message
// names both replacements, even for risk.final.reviewers, which shares its
// type with the still-supported implement.final.reviewers.
func removedRatingKey(key string) bool {
	parts := strings.Split(key, ".")
	switch {
	case len(parts) == 4 && parts[0] == "implement" && parts[1] == "complexity" &&
		parts[3] == "worker":
		return true
	case len(parts) == 4 && parts[0] == "implement" && parts[1] == "risk" &&
		parts[3] == "reviewers":
		return true
	case len(parts) == 5 && parts[0] == "implement" && parts[1] == "risk" &&
		parts[3] == "final" && parts[4] == "reviewers":
		return true
	default:
		return false
	}
}

// sortedKeys keeps merge order deterministic so errors report the same key.
func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// allowed reports whether key matches any schema pattern. A "*" segment
// matches one map key, which is how arbitrary doc type names are allowed.
func allowed(patterns []string, key string) bool {
	segments := strings.Split(key, ".")
	for _, pattern := range patterns {
		parts := strings.Split(pattern, ".")
		if len(parts) != len(segments) {
			continue
		}
		match := true
		for i := range parts {
			if parts[i] != "*" && parts[i] != segments[i] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// Keys returns the accepted config keys in schema order. A "*" segment matches
// one arbitrary map key, such as a ticket system name. It exposes the same
// allow-list that merge validates against, so a doc generator can list the
// settings without repeating the schema.
func Keys() ([]string, error) {
	return allowedKeys()
}

// allowedKeys derives the accepted dotted keys from the Config struct tags, so
// the schema and the struct cannot drift apart.
func allowedKeys() ([]string, error) {
	keys, err := structKeys(reflect.TypeFor[Config](), "")
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, errors.New("config schema is empty")
	}
	return keys, nil
}

// structKeys walks a struct type and returns dotted patterns for its leaves.
func structKeys(t reflect.Type, prefix string) ([]string, error) {
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("config schema: %s is not a struct", t)
	}
	var keys []string
	for field := range t.Fields() {
		tag := field.Tag.Get("toml")
		name, _, _ := strings.Cut(tag, ",")
		if name == "-" {
			continue
		}
		if name == "" {
			return nil, fmt.Errorf("config schema: field %s has no toml tag", field.Name)
		}
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		switch field.Type.Kind() {
		case reflect.Struct:
			nested, err := structKeys(field.Type, path)
			if err != nil {
				return nil, err
			}
			keys = append(keys, nested...)
		case reflect.Map:
			if field.Type.Elem().Kind() != reflect.Struct {
				keys = append(keys, path+".*")
				continue
			}
			nested, err := structKeys(field.Type.Elem(), path+".*")
			if err != nil {
				return nil, err
			}
			keys = append(keys, nested...)
		default:
			keys = append(keys, path)
		}
	}
	return keys, nil
}

// decode turns flattened values into the typed Config.
func decode(flat map[string]any) (Config, error) {
	encoded, err := toml.Marshal(unflatten(flat))
	if err != nil {
		return Config{}, fmt.Errorf("encode merged config: %w", err)
	}
	var cfg Config
	decoder := toml.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		if decodeErr, ok := errors.AsType[*toml.DecodeError](err); ok {
			if key := decodeErr.Key(); len(key) > 0 {
				return Config{}, fmt.Errorf(
					"decode merged config: %s: %w",
					strings.Join(key, "."),
					err,
				)
			}
		}
		return Config{}, fmt.Errorf("decode merged config: %w", err)
	}
	return cfg, nil
}

// unflatten rebuilds a nested table from dotted keys.
func unflatten(flat map[string]any) map[string]any {
	root := map[string]any{}
	for _, key := range sortedKeys(flat) {
		parts := strings.Split(key, ".")
		table := root
		for i, part := range parts {
			if i == len(parts)-1 {
				table[part] = flat[key]
				break
			}
			next, ok := table[part].(map[string]any)
			if !ok {
				next = map[string]any{}
				table[part] = next
			}
			table = next
		}
	}
	return root
}

// Validate rejects settings that parse but cannot work: unknown lint levels,
// empty folders, and paths that escape the project root.
func (c Config) Validate() error {
	switch c.Implement.Style {
	case StyleSession, StyleOrchestrated:
	default:
		return fmt.Errorf(
			"implement.style must be %s or %s, got %q",
			StyleSession,
			StyleOrchestrated,
			c.Implement.Style,
		)
	}
	switch c.Implement.Commit {
	case CommitCheckpoint, CommitUnsigned, CommitSign, CommitNone:
	default:
		return fmt.Errorf(
			"implement.commit must be %s, %s, %s, or %s, got %q",
			CommitCheckpoint,
			CommitUnsigned,
			CommitSign,
			CommitNone,
			c.Implement.Commit,
		)
	}
	switch c.Implement.Permissions {
	case "edit", "yolo":
	default:
		return fmt.Errorf("implement.permissions must be edit or yolo, got %q", c.Implement.Permissions)
	}
	switch c.Implement.ReviewerSession {
	case "phase", "task":
	default:
		return fmt.Errorf(
			"implement.reviewer_session must be phase or task, got %q",
			c.Implement.ReviewerSession,
		)
	}
	switch c.Implement.ReviewCadence {
	case CadenceChange, CadencePhase, CadenceTask:
	default:
		return fmt.Errorf(
			"implement.review_cadence must be change, phase, or task, got %q",
			c.Implement.ReviewCadence,
		)
	}
	if c.Implement.MaxRounds < 0 {
		return errors.New("implement.max_rounds must not be negative")
	}
	if err := c.validateReviewSettings(); err != nil {
		return err
	}
	if err := c.validateVerifyGates(); err != nil {
		return err
	}
	if err := c.validatePreChecks(); err != nil {
		return err
	}
	if err := ValidateShip(c.Implement.Final.Ship); err != nil {
		return fmt.Errorf("implement.final.ship %w", err)
	}
	if c.Implement.Teams < 1 {
		return errors.New("implement.teams must be at least 1")
	}
	switch c.Implement.Runner {
	case RunnerAuto, RunnerHeadless, RunnerHerdr:
	default:
		return fmt.Errorf(
			"implement.runner must be %s, %s, or %s, got %q",
			RunnerAuto,
			RunnerHeadless,
			RunnerHerdr,
			c.Implement.Runner,
		)
	}
	switch c.Implement.UI {
	case UIAuto, UIDashboard, UIPlain:
	default:
		return fmt.Errorf(
			"implement.ui must be %s, %s, or %s, got %q",
			UIAuto,
			UIDashboard,
			UIPlain,
			c.Implement.UI,
		)
	}
	switch c.Implement.HerdrSplit {
	case HerdrSplitRight, HerdrSplitDown:
	default:
		return fmt.Errorf(
			"implement.herdr_split must be %s or %s, got %q",
			HerdrSplitRight,
			HerdrSplitDown,
			c.Implement.HerdrSplit,
		)
	}
	switch c.Herdr.App {
	case HerdrAppAsk, HerdrAppOn, HerdrAppOff:
	default:
		return fmt.Errorf(
			"herdr.app must be %s, %s, or %s, got %q",
			HerdrAppAsk,
			HerdrAppOn,
			HerdrAppOff,
			c.Herdr.App,
		)
	}
	for _, duration := range []struct {
		key   string
		value string
	}{
		{key: "implement.call_timeout", value: c.Implement.CallTimeout},
		{key: "implement.wait.timeout", value: c.Implement.Wait.Timeout},
		{key: "implement.wait.poll", value: c.Implement.Wait.Poll},
		{key: "implement.retry.backoff", value: c.Implement.Retry.Backoff},
		{key: "implement.max_run_duration", value: c.Implement.MaxRunDuration},
	} {
		if err := validateDuration(duration.key, duration.value); err != nil {
			return err
		}
	}
	if err := c.validateRetry(); err != nil {
		return err
	}
	if err := c.validateProfiles(); err != nil {
		return err
	}
	if err := c.validateRatingTables(); err != nil {
		return err
	}
	if err := validateHarnessIgnores(c.Implement.IgnoreHarnesses); err != nil {
		return err
	}
	if err := validateResolvedReviewContext("implement.review_context", c.Implement.ReviewContext); err != nil {
		return err
	}
	if err := validateGlobs("implement.review_generated", c.Implement.ReviewGenerated); err != nil {
		return err
	}
	for _, name := range sortedHarnessNames(c.Harness) {
		if err := validateIgnores("harness."+name+".ignore", c.Harness[name].Ignore); err != nil {
			return err
		}
	}
	if err := c.validateDocs(); err != nil {
		return err
	}
	if err := validateProjectPath("change.dir", c.Change.Dir); err != nil {
		return err
	}
	if err := c.validatePublish(); err != nil {
		return err
	}
	if err := c.validateTickets(); err != nil {
		return err
	}
	return c.validateLenses()
}

// validateRetry checks the transient-failure retry settings.
func (c Config) validateRetry() error {
	if c.Implement.Retry.MaxTries < 0 {
		return fmt.Errorf(
			"implement.retry.max_tries must not be negative, got %d",
			c.Implement.Retry.MaxTries,
		)
	}
	for i, pattern := range c.Implement.Retry.Patterns {
		if strings.TrimSpace(pattern) == "" {
			return fmt.Errorf("implement.retry.patterns[%d] must not be empty", i)
		}
	}
	return nil
}

func (c Config) validatePublish() error {
	switch c.Publish.Provider {
	case "", PublishProviderGitHub:
	default:
		return fmt.Errorf(
			"publish.provider must be %s or empty, got %q",
			PublishProviderGitHub,
			c.Publish.Provider,
		)
	}
	if strings.TrimSpace(c.Publish.Remote) == "" {
		return errors.New("publish.remote must not be empty")
	}
	if strings.ContainsAny(c.Publish.Remote, " \t\n\r") {
		return fmt.Errorf("publish.remote must not contain whitespace, got %q", c.Publish.Remote)
	}
	if strings.ContainsAny(c.Publish.Base, " \t\n\r") {
		return fmt.Errorf("publish.base must not contain whitespace, got %q", c.Publish.Base)
	}
	return nil
}

// validateDocs checks lint levels, the docs root and type folders, high-level
// doc tables, and the nav path.
func (c Config) validateDocs() error {
	for _, level := range []struct {
		key   string
		value string
	}{
		{key: "docs.lint.existing", value: c.Docs.Lint.Existing},
		{key: "docs.lint.changed", value: c.Docs.Lint.Changed},
		{key: "docs.lint.covers_overlap", value: c.Docs.Lint.CoversOverlap},
		{key: "docs.lint.root_docs", value: c.Docs.Lint.RootDocs},
	} {
		switch level.value {
		case "off", "warn", "error":
		default:
			return fmt.Errorf("%s must be off, warn, or error, got %q", level.key, level.value)
		}
	}
	if c.Docs.Lint.SummaryMax < 0 {
		return fmt.Errorf("docs.lint.summary_max must not be negative, got %d", c.Docs.Lint.SummaryMax)
	}
	if c.Docs.Lint.SummaryMin < 0 {
		return fmt.Errorf("docs.lint.summary_min must not be negative, got %d", c.Docs.Lint.SummaryMin)
	}
	if c.Docs.Lint.AreaMaxLive < 0 {
		return fmt.Errorf(
			"docs.lint.area_max_live must not be negative, got %d",
			c.Docs.Lint.AreaMaxLive,
		)
	}
	if err := c.validateAreas(); err != nil {
		return err
	}
	if err := validateProjectPath("docs.root", c.Docs.Root); err != nil {
		return err
	}
	for _, name := range c.DocTypeNames() {
		docType := c.Docs.Types[name]
		key := "docs.types." + name
		if err := validateProjectPath(key+".dir", docType.Dir); err != nil {
			return err
		}
		if docType.MaxLines < 0 {
			return fmt.Errorf("%s.max_lines must not be negative", key)
		}
		if docType.MaxSpansPer100Lines < 0 {
			return fmt.Errorf("%s.max_spans_per_100_lines must not be negative", key)
		}
		for _, lang := range docType.AllowedFences {
			if strings.TrimSpace(lang) == "" {
				return fmt.Errorf("%s.allowed_fences must not hold a blank entry", key)
			}
		}
	}
	if err := c.validateHighLevelDocs(); err != nil {
		return err
	}
	if err := c.validateGeneratedDocs(); err != nil {
		return err
	}
	if err := c.validateFences(); err != nil {
		return err
	}
	if err := validateGlobs("docs.names.exclude", c.Docs.Names.Exclude); err != nil {
		return err
	}
	if err := validateGlobs("docs.names.path_ignore", c.Docs.Names.PathIgnore); err != nil {
		return err
	}
	if err := validateGlobs("docs.coverage.ignore", c.Docs.Coverage.Ignore); err != nil {
		return err
	}
	if err := validateGlobs("docs.lint.root_doc_ignore", c.Docs.Lint.RootDocIgnore); err != nil {
		return err
	}
	if err := c.validateVocabs(); err != nil {
		return err
	}
	if c.Docs.Nav != "" {
		if err := validateProjectPath("docs.nav", c.Docs.Nav); err != nil {
			return err
		}
	}
	return nil
}

// reservedAreaNames are folder names the decisions layout means to use itself,
// so an area cannot take one.
var reservedAreaNames = map[string]bool{
	"areas":    true,
	"replaced": true,
	"unsorted": true,
}

// validateAreas checks every [docs.areas.<name>] table. The name is the value
// a decision doc carries in area, and the summary follows the doc summary rule.
// An empty table declares no areas and turns the feature off.
func (c Config) validateAreas() error {
	for _, name := range c.Docs.AreaNames() {
		key := "docs.areas." + name
		if reservedAreaNames[name] {
			return fmt.Errorf("%s: area name %q is reserved for the decisions folder layout", key, name)
		}
		if !ValidAreaName(name) {
			return fmt.Errorf(
				"%s: area name must use lowercase letters, digits, and hyphens",
				key,
			)
		}
		summary := strings.TrimSpace(c.Docs.Areas[name].Summary)
		switch {
		case summary == "":
			return fmt.Errorf("%s.summary must not be empty", key)
		case strings.ContainsAny(summary, "\r\n"):
			return fmt.Errorf("%s.summary must be one line", key)
		case strings.Contains(summary, "```"), strings.Contains(summary, "~~~"):
			return fmt.Errorf("%s.summary holds a code fence; write one plain sentence", key)
		}
		if limit := c.Docs.Lint.SummaryMax; limit > 0 {
			if length := utf8.RuneCountInString(summary); length > limit {
				return fmt.Errorf(
					"%s.summary is %d characters, max %d (docs.lint.summary_max)",
					key,
					length,
					limit,
				)
			}
		}
	}
	return nil
}

// applyTicketDefaults fills the optional fetch settings. A system with an empty
// table still loads, so a link can be added before its fetcher exists.
func (c Config) applyTicketDefaults() {
	for name, system := range c.Tickets {
		if system.Timeout == "" {
			system.Timeout = DefaultTicketTimeout.String()
		}
		if system.MaxBytes == 0 {
			system.MaxBytes = DefaultTicketMaxBytes
		}
		c.Tickets[name] = system
	}
}

// applyHighLevelDefaults fills the optional high-level doc settings. The file
// guard is the safe default for a doc a project adds itself.
func (c Config) applyHighLevelDefaults() {
	for name, doc := range c.Docs.HighLevel {
		if doc.Guard == "" {
			doc.Guard = GuardFile
		}
		c.Docs.HighLevel[name] = doc
	}
}

// applyLensDefaults fills an omitted stage list, so every consumer sees the
// stages a lens applies to without repeating the default.
func (c Config) applyLensDefaults() {
	for name, lens := range c.Lenses {
		lens.Stages = lens.StagesOrDefault()
		c.Lenses[name] = lens
	}
}

// validateTickets checks every [tickets.<system>] table. A table may be partial:
// an empty fetch is valid but cannot answer a fetch. The other keys must work
// as written, because a typo would only surface when a skill runs the command.
func (c Config) validateTickets() error {
	names := make([]string, 0, len(c.Tickets))
	for name := range c.Tickets {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		key := "tickets." + name
		if !ticketSystemNamePattern.MatchString(name) {
			return fmt.Errorf(
				"%s: system name must start with a lowercase letter and use lowercase letters, digits, hyphens, and underscores",
				key,
			)
		}
		system := c.Tickets[name]
		hasKey := false
		for i, arg := range system.Fetch {
			if strings.TrimSpace(arg) == "" {
				return fmt.Errorf("%s.fetch[%d] must not be empty", key, i)
			}
			if strings.Contains(arg, TicketKeyPlaceholder) {
				hasKey = true
			}
		}
		if len(system.Fetch) > 0 && !hasKey {
			return fmt.Errorf("%s.fetch must use %s so the ticket key reaches the command", key, TicketKeyPlaceholder)
		}
		if system.URL != "" {
			if !strings.Contains(system.URL, TicketKeyPlaceholder) {
				return fmt.Errorf("%s.url must use %s so the link names the ticket", key, TicketKeyPlaceholder)
			}
			parsed, err := url.Parse(system.URL)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
				return fmt.Errorf("%s.url %q must be an http or https URL", key, system.URL)
			}
		}
		if system.Timeout != "" {
			parsed, err := time.ParseDuration(system.Timeout)
			if err != nil {
				return fmt.Errorf("%s.timeout %q is not a duration, for example 20s", key, system.Timeout)
			}
			if parsed <= 0 {
				return fmt.Errorf("%s.timeout must be greater than zero", key)
			}
		}
		if system.MaxBytes < 0 {
			return fmt.Errorf("%s.max_bytes must not be negative", key)
		}
	}
	return nil
}

// validateLenses checks every [lenses.<name>] table. The shape must work when a
// command scaffolds it, so a bad name, title, or stage fails at load rather
// than mid-run.
func (c Config) validateLenses() error {
	names := make([]string, 0, len(c.Lenses))
	for name := range c.Lenses {
		names = append(names, name)
	}
	sort.Strings(names)
	seenTitles := make(map[string]string, len(c.Lenses))
	for _, name := range names {
		key := "lenses." + name
		if !lensNamePattern.MatchString(name) {
			return fmt.Errorf(
				"%s: name must be a lowercase slug of letters, digits, and single hyphens",
				key,
			)
		}
		lens := c.Lenses[name]
		title := strings.TrimSpace(lens.Title)
		if title == "" {
			return fmt.Errorf("%s.title must not be empty", key)
		}
		if docshape.IsLensReserved(title) {
			return fmt.Errorf(
				"%s.title %q is a built-in section name; choose another heading",
				key,
				title,
			)
		}
		lower := strings.ToLower(title)
		if other, ok := seenTitles[lower]; ok {
			return fmt.Errorf(
				"%s.title %q duplicates lenses.%s; every lens needs a distinct heading",
				key,
				title,
				other,
			)
		}
		seenTitles[lower] = name
		if strings.TrimSpace(lens.Guidance) == "" {
			return fmt.Errorf("%s.guidance must name a Markdown file", key)
		}
		for i, stage := range lens.Stages {
			switch stage {
			case LensStageProposal, LensStageDesign, LensStageReview:
			default:
				return fmt.Errorf(
					"%s.stages[%d] must be proposal, design, or review, got %q",
					key,
					i,
					stage,
				)
			}
		}
	}
	return nil
}

// validateGlobs checks a list of doublestar patterns: no blank entry, no
// duplicate, and every pattern valid.
func validateGlobs(key string, patterns []string) error {
	seen := make(map[string]bool, len(patterns))
	for i, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		switch {
		case pattern == "":
			return fmt.Errorf("%s[%d] must not be empty", key, i)
		case seen[pattern]:
			return fmt.Errorf("%s lists %q twice", key, pattern)
		case !doublestar.ValidatePattern(pattern):
			return fmt.Errorf("%s[%d] has invalid glob %q", key, i, pattern)
		}
		seen[pattern] = true
	}
	return nil
}

// validateDuration checks an optional Go duration setting. An empty value is
// left unset.
func validateDuration(key, value string) error {
	if value == "" {
		return nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fmt.Errorf("%s %q is not a duration, for example 30m", key, value)
	}
	if parsed < 0 {
		return fmt.Errorf("%s must not be negative", key)
	}
	return nil
}

// validatePreChecks checks every [implement.pre_checks.<name>] table. A name
// must be usable, an enabled check must say what to run and how to fix it, and
// a timeout must be a positive duration. An each_turn check must fit the
// per-turn cap and must not repeat a verify or final-gate command.
func (c Config) validatePreChecks() error {
	for _, name := range sortedMapKeys(c.Implement.PreChecks) {
		key := "implement.pre_checks." + name
		if !preCheckNamePattern.MatchString(name) {
			return fmt.Errorf(
				"%s: name must be a lowercase slug of letters, digits, and single hyphens",
				key,
			)
		}
		check := c.Implement.PreChecks[name]
		if !check.Disabled {
			if strings.TrimSpace(check.Run) == "" {
				return fmt.Errorf("%s.run must not be empty", key)
			}
			if strings.TrimSpace(check.Remedy) == "" {
				return fmt.Errorf("%s.remedy must not be empty", key)
			}
		}
		var timeout time.Duration
		if check.Timeout != "" {
			parsed, err := time.ParseDuration(check.Timeout)
			if err != nil {
				return fmt.Errorf("%s.timeout %q is not a duration, for example 10s", key, check.Timeout)
			}
			if parsed <= 0 {
				return fmt.Errorf("%s.timeout must be greater than zero", key)
			}
			timeout = parsed
		}
		if check.Disabled || !check.EachTurn {
			continue
		}
		if timeout > MaxEachTurnTimeout {
			return fmt.Errorf(
				"%s.timeout %q exceeds the %s cap for an each_turn check; move heavy work to implement.verify",
				key, check.Timeout, MaxEachTurnTimeout,
			)
		}
		if gate, gateCheck, ok := c.gateCommand(check.Run); ok {
			return fmt.Errorf(
				"%s.run %q repeats the %s check %q; an each_turn check must not run a gate command",
				key, check.Run, gate, gateCheck,
			)
		}
	}
	return nil
}

// gateCommand finds the verify or final-gate check whose command matches run
// after whitespace is collapsed. It compares command strings only, so the rule
// needs no knowledge of the project's language or tools.
func (c Config) gateCommand(run string) (gate, check string, ok bool) {
	normalized := strings.Join(strings.Fields(run), " ")
	gates := []struct {
		key    string
		checks []CheckConfig
	}{
		{"implement.verify", c.Implement.Verify.Checks},
		{"implement.final.verify", c.Implement.Final.Verify.Checks},
	}
	for _, gate := range gates {
		for _, candidate := range gate.checks {
			if strings.Join(strings.Fields(candidate.Run), " ") == normalized {
				return gate.key, candidate.Name, true
			}
		}
	}
	return "", "", false
}

// validateVerifyGates checks both plain gates.
func (c Config) validateVerifyGates() error {
	if err := c.Implement.Verify.validate("implement.verify", false); err != nil {
		return err
	}
	return c.Implement.Final.Verify.validate("implement.final.verify", true)
}

// validate checks one gate's checks and budget. inherit permits a zero
// max_fails, which the final gate uses to inherit implement.verify.
func (v VerifyConfig) validate(key string, inherit bool) error {
	if !inherit && v.MaxFails < 1 {
		return fmt.Errorf("%s.max_fails must be at least 1", key)
	}
	if inherit && v.MaxFails < 0 {
		return fmt.Errorf("%s.max_fails must not be negative", key)
	}
	envNames := make([]string, 0, len(v.Env))
	for name := range v.Env {
		envNames = append(envNames, name)
	}
	sort.Strings(envNames)
	for _, name := range envNames {
		if name == "" || strings.ContainsAny(name, "=\x00") {
			return fmt.Errorf("%s.env has invalid variable name %q", key, name)
		}
	}
	seen := make(map[string]bool, len(v.Checks))
	for _, check := range v.Checks {
		name := strings.TrimSpace(check.Name)
		switch {
		case name == "":
			return fmt.Errorf("%s.checks must have a name", key)
		case strings.TrimSpace(check.Run) == "":
			return fmt.Errorf("%s.checks %q must have a run command", key, name)
		case seen[name]:
			return fmt.Errorf("%s.checks lists %q twice", key, name)
		}
		seen[name] = true
		for _, pattern := range check.Paths {
			if !doublestar.ValidatePattern(pattern) {
				return fmt.Errorf(
					"%s.checks %q has invalid path pattern %q",
					key,
					name,
					pattern,
				)
			}
		}
		if err := validateFresh(key, name, check, inherit); err != nil {
			return err
		}
	}
	return nil
}

// validateFresh checks a check's fresh-command settings. Only a final gate may
// opt a check into the fresh-once rule, and fresh_paths has nothing to mark
// without a fresh command to run.
func validateFresh(key, name string, check CheckConfig, final bool) error {
	if strings.TrimSpace(check.Fresh) == "" {
		if len(check.FreshPaths) > 0 {
			return fmt.Errorf(
				"%s.checks %q sets fresh_paths without fresh; add the command that ignores the tool cache",
				key,
				name,
			)
		}
		return nil
	}
	if !final {
		return fmt.Errorf(
			"%s.checks %q sets fresh, which is valid only in a final verify gate such as implement.final.verify",
			key,
			name,
		)
	}
	for _, pattern := range check.FreshPaths {
		if !doublestar.ValidatePattern(pattern) {
			return fmt.Errorf(
				"%s.checks %q has invalid fresh_paths pattern %q",
				key,
				name,
				pattern,
			)
		}
	}
	return nil
}

// validateProfiles checks every named profile's run settings.
func (c Config) validateProfiles() error {
	profileNames := make([]string, 0, len(c.Implement.Profiles))
	for name := range c.Implement.Profiles {
		profileNames = append(profileNames, name)
	}
	sort.Strings(profileNames)
	for _, name := range profileNames {
		profile := c.Implement.Profiles[name]
		if strings.TrimSpace(name) == "" {
			return errors.New("implement.profiles has an empty profile name")
		}
		if profile.MaxRounds < 0 {
			return fmt.Errorf("implement.profiles.%s.max_rounds must not be negative", name)
		}
		if err := profile.Final.validate("implement.profiles." + name + ".final"); err != nil {
			return err
		}
		if profile.Teams < 0 {
			return fmt.Errorf("implement.profiles.%s.teams must not be negative", name)
		}
		if err := validateReviewContextEntries(
			Origin{Layer: LayerProfile, File: name},
			"implement.profiles."+name+".review_context",
			profile.ReviewContext,
		); err != nil {
			return err
		}
		if err := validateGlobs(
			"implement.profiles."+name+".review_generated",
			profile.ReviewGenerated,
		); err != nil {
			return err
		}
		switch profile.ReviewerSession {
		case "", "phase", "task":
		default:
			return fmt.Errorf(
				"implement.profiles.%s.reviewer_session must be phase or task, got %q",
				name,
				profile.ReviewerSession,
			)
		}
		switch profile.ReviewCadence {
		case "", CadenceChange, CadencePhase, CadenceTask:
		default:
			return fmt.Errorf(
				"implement.profiles.%s.review_cadence must be change, phase, or task, got %q",
				name,
				profile.ReviewCadence,
			)
		}
	}
	return nil
}

// validate checks a FinalConfig's round budget, effort, verify gate, and ship
// recipe.
func (f FinalConfig) validate(prefix string) error {
	if f.MaxRounds < 0 {
		return fmt.Errorf("%s.max_rounds must not be negative", prefix)
	}
	if f.BlockingAfter < 0 {
		return fmt.Errorf("%s.blocking_after must not be negative", prefix)
	}
	for _, category := range f.LateBlocking {
		if strings.TrimSpace(category) == "" {
			return fmt.Errorf("%s.late_blocking must not list an empty category", prefix)
		}
	}
	if err := validateFinalEffort(prefix, f.Effort); err != nil {
		return err
	}
	if err := f.Verify.validate(prefix+".verify", true); err != nil {
		return err
	}
	if err := ValidateShip(f.Ship); err != nil {
		return fmt.Errorf("%s.ship %w", prefix, err)
	}
	return nil
}

// validateReviewSettings checks the task and phase late-round narrowing, then
// the final gate's round budget and effort.
func (c Config) validateReviewSettings() error {
	if c.Implement.BlockingAfter < 0 {
		return errors.New("implement.blocking_after must not be negative")
	}
	for _, category := range c.Implement.LateBlocking {
		if strings.TrimSpace(category) == "" {
			return errors.New("implement.late_blocking must not list an empty category")
		}
	}
	return c.validateFinalSettings()
}

// validateFinalSettings checks the plain final gate's round budget and effort.
func (c Config) validateFinalSettings() error {
	if c.Implement.Final.MaxRounds < 0 {
		return errors.New("implement.final.max_rounds must not be negative")
	}
	if c.Implement.Final.BlockingAfter < 0 {
		return errors.New("implement.final.blocking_after must not be negative")
	}
	for _, category := range c.Implement.Final.LateBlocking {
		if strings.TrimSpace(category) == "" {
			return errors.New("implement.final.late_blocking must not list an empty category")
		}
	}
	if err := ValidateEffort("plan.advisor_effort", c.Plan.AdvisorEffort); err != nil {
		return err
	}
	return validateFinalEffort("implement.final", c.Implement.Final.Effort)
}

// validateFinalEffort checks the harness effort a final gate may ask for.
func validateFinalEffort(prefix, effort string) error {
	return ValidateEffort(prefix+".effort", effort)
}

// EffortLevels are the reasoning levels an effort setting or role suffix may
// name, from least to most effort. An empty effort means the harness default.
var EffortLevels = []string{"low", "medium", "high", "xhigh", "max"}

// ValidateEffort checks a harness effort setting under its full key name. An
// empty effort is valid and means the harness default.
func ValidateEffort(key, effort string) error {
	if effort == "" {
		return nil
	}
	if slices.Contains(EffortLevels, effort) {
		return nil
	}
	return fmt.Errorf("%s must be low, medium, high, xhigh, or max", key)
}

// validateRatingTables checks the pair, complexity, and risk tables, whose
// values all key off the same three rating levels.
func (c Config) validateRatingTables() error {
	if err := c.validatePairs(); err != nil {
		return err
	}
	if err := c.validateComplexity(); err != nil {
		return err
	}
	if err := c.validateRisk(); err != nil {
		return err
	}
	return c.validateSuggest()
}

// validatePairs checks every named pair, every rating_pairs entry, and the
// pair a profile selects. A rating or profile pair must name a pair that some
// config layer defines.
func (c Config) validatePairs() error {
	for _, name := range sortedMapKeys(c.Implement.Pairs) {
		key := "implement.pairs." + name
		if strings.TrimSpace(name) == "" {
			return errors.New("implement.pairs has an empty pair name")
		}
		if strings.TrimSpace(c.Implement.Pairs[name].Worker) == "" {
			return fmt.Errorf("%s.worker must not be empty", key)
		}
	}
	for _, level := range sortedMapKeys(c.Implement.RatingPairs) {
		if err := validateRatingLevel("implement.rating_pairs", level); err != nil {
			return err
		}
		name := strings.TrimSpace(c.Implement.RatingPairs[level])
		if name == "" {
			return fmt.Errorf("implement.rating_pairs.%s must name a pair", level)
		}
		if _, ok := c.Implement.Pairs[name]; !ok {
			return fmt.Errorf(
				"implement.rating_pairs.%s names %q, which is not in implement.pairs",
				level,
				name,
			)
		}
	}
	if name := strings.TrimSpace(c.Implement.Pair); name != "" {
		if _, ok := c.Implement.Pairs[name]; !ok {
			return fmt.Errorf("implement.pair names %q, which is not in implement.pairs", name)
		}
	}
	for _, name := range sortedMapKeys(c.Implement.Profiles) {
		pair := strings.TrimSpace(c.Implement.Profiles[name].Pair)
		if pair == "" {
			continue
		}
		if _, ok := c.Implement.Pairs[pair]; !ok {
			return fmt.Errorf(
				"implement.profiles.%s.pair names %q, which is not in implement.pairs",
				name,
				pair,
			)
		}
	}
	return nil
}

// validateComplexity checks implement.complexity.<level> entries. Keys must be
// low, medium, or high (mirroring change.Level, which config cannot import
// because change loads docs and docs loads config).
func (c Config) validateComplexity() error {
	for _, level := range sortedMapKeys(c.Implement.Complexity) {
		if err := validateRatingLevel("implement.complexity", level); err != nil {
			return err
		}
		if c.Implement.Complexity[level].MaxRounds < 0 {
			return fmt.Errorf("implement.complexity.%s.max_rounds must not be negative", level)
		}
	}
	return nil
}

// validateRisk checks implement.risk.<level> entries. Keys must be low,
// medium, or high.
func (c Config) validateRisk() error {
	for _, level := range sortedMapKeys(c.Implement.Risk) {
		if err := validateRatingLevel("implement.risk", level); err != nil {
			return err
		}
		entry := c.Implement.Risk[level]
		switch entry.ReviewCadence {
		case "", CadenceChange, CadencePhase, CadenceTask:
		default:
			return fmt.Errorf(
				"implement.risk.%s.review_cadence must be change, phase, or task, got %q",
				level,
				entry.ReviewCadence,
			)
		}
		if err := entry.Final.validate("implement.risk." + level + ".final"); err != nil {
			return err
		}
	}
	return nil
}

// validateSuggest checks implement.suggest entries. Keys must be low, medium,
// or high, cadence values must be change, phase, or task, and the defer limit
// must not be negative.
func (c Config) validateSuggest() error {
	for _, level := range sortedMapKeys(c.Implement.Suggest.Cadence) {
		if err := validateRatingLevel("implement.suggest.cadence", level); err != nil {
			return err
		}
		switch cadence := c.Implement.Suggest.Cadence[level]; cadence {
		case "", CadenceChange, CadencePhase, CadenceTask:
		default:
			return fmt.Errorf(
				"implement.suggest.cadence.%s must be change, phase, or task, got %q",
				level,
				cadence,
			)
		}
	}
	if c.Implement.Suggest.DeferLimit < 0 {
		return errors.New("implement.suggest.defer_limit must not be negative")
	}
	return nil
}

func validateRatingLevel(key, level string) error {
	switch level {
	case "low", "medium", "high":
		return nil
	default:
		return fmt.Errorf("%s.%s must be low, medium, or high, got %q", key, level, level)
	}
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// validateProjectPath requires a non-empty relative path that stays inside the
// project root.
func validateProjectPath(key, value string) error {
	switch {
	case value == "":
		return fmt.Errorf("%s must not be empty", key)
	case filepath.IsAbs(value):
		return fmt.Errorf("%s %q must be relative to the project root", key, value)
	case value == ".." || strings.HasPrefix(value, ".."+string(filepath.Separator)):
		return fmt.Errorf("%s %q must stay inside the project root", key, value)
	}
	return nil
}

// validateHarnessIgnores checks implement.ignore_harnesses against the known
// harness names, so a typo fails instead of hiding nothing.
func validateHarnessIgnores(values []string) error {
	if err := validateIgnores("implement.ignore_harnesses", values); err != nil {
		return err
	}
	known := make(map[string]bool, len(harness.Names()))
	for _, name := range harness.Names() {
		known[name] = true
	}
	for _, value := range values {
		name := strings.TrimSpace(value)
		if !known[name] {
			return fmt.Errorf(
				"implement.ignore_harnesses has unknown harness %q; supported harnesses are %s",
				name,
				strings.Join(harness.Names(), ", "),
			)
		}
	}
	return nil
}

// validateResolvedReviewContext rejects blank and repeated entries and a
// reserved entry the merge did not resolve.
func validateResolvedReviewContext(key string, values []string) error {
	if err := validateIgnores(key, values); err != nil {
		return err
	}
	for _, entry := range values {
		if strings.HasPrefix(entry, "@") && entry != review.Default {
			return fmt.Errorf(
				"%s has unresolved reserved entry %q; @inherit needs a lower layer list",
				key,
				entry,
			)
		}
	}
	return nil
}

// validateIgnores rejects blank and duplicate entries. Both would hide
// nothing and are almost always a typo.
func validateIgnores(key string, values []string) error {
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			return fmt.Errorf("%s must not contain an empty entry", key)
		}
		if seen[value] {
			return fmt.Errorf("%s lists %q twice", key, value)
		}
		seen[value] = true
	}
	return nil
}

// sortedHarnessNames returns configured harness names in a stable order.
func sortedHarnessNames(harnesses map[string]HarnessConfig) []string {
	names := make([]string, 0, len(harnesses))
	for name := range harnesses {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ChangesDir returns the active changes folder for a project root.
func (c Config) ChangesDir(projectDir string) string {
	return filepath.Join(projectDir, c.Change.Dir)
}

// DocsDir returns the docs root for a project root.
func (c Config) DocsDir(projectDir string) string {
	return filepath.Join(projectDir, c.Docs.Root)
}

// RootDir returns the cleaned, slash-separated docs root, defaulting to docs.
// Every caller that resolves the root uses this, so the default lives once.
func (d DocsConfig) RootDir() string {
	root := strings.TrimSpace(d.Root)
	if root == "" {
		root = "docs"
	}
	return path.Clean(filepath.ToSlash(root))
}

// DecisionsDir returns the folder where `done` writes ADRs. It reports false
// when no "decision" doc type is configured.
func (c Config) DecisionsDir(projectDir string) (string, bool) {
	decision, ok := c.Docs.Types["decision"]
	if !ok {
		return "", false
	}
	return filepath.Join(c.DocsDir(projectDir), decision.Dir), true
}

// DocTypeNames returns configured doc type names in sorted order.
func (c Config) DocTypeNames() []string {
	names := make([]string, 0, len(c.Docs.Types))
	for name := range c.Docs.Types {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// AreaNames returns declared ADR area names in sorted order. TOML tables are
// maps, so the order in the file is not kept.
func (d DocsConfig) AreaNames() []string {
	names := make([]string, 0, len(d.Areas))
	for name := range d.Areas {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// HighLevelNames returns configured high-level doc names in sorted order.
// TOML tables are maps, so the order in the file is not kept.
func (d DocsConfig) HighLevelNames() []string {
	names := make([]string, 0, len(d.HighLevel))
	for name := range d.HighLevel {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// GeneratedNames returns configured generated region names in sorted order.
func (d DocsConfig) GeneratedNames() []string {
	return SortedGeneratedNames(d.Generated)
}

// FenceLangs returns configured fence languages in sorted order. TOML tables
// are maps, so the order in the file is not kept.
func (d DocsConfig) FenceLangs() []string {
	langs := make([]string, 0, len(d.Fences))
	for lang := range d.Fences {
		langs = append(langs, lang)
	}
	sort.Strings(langs)
	return langs
}

// SortedGeneratedNames returns the keys of a generated-region table in sorted
// order. DocsConfig and the generated package share it, so the order a region
// is checked and written in has one definition.
func SortedGeneratedNames(generated map[string]Generated) []string {
	names := make([]string, 0, len(generated))
	for name := range generated {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// validateGeneratedDocs checks every [docs.generated.<name>] table. A name that
// no marker can use, an empty command, and a bad timeout all fail at load, so a
// typo surfaces before a check runs.
func (c Config) validateGeneratedDocs() error {
	for _, name := range c.Docs.GeneratedNames() {
		key := "docs.generated." + name
		generator := c.Docs.Generated[name]
		if !ValidGeneratedName(name) {
			return fmt.Errorf(
				"%s: region name must use lowercase letters, digits, and hyphens",
				key,
			)
		}
		if len(generator.Run) == 0 {
			return fmt.Errorf("%s.run must not be empty", key)
		}
		for i, arg := range generator.Run {
			if strings.TrimSpace(arg) == "" {
				return fmt.Errorf("%s.run[%d] must not be empty", key, i)
			}
		}
		if generator.Timeout != "" {
			parsed, err := time.ParseDuration(generator.Timeout)
			if err != nil {
				return fmt.Errorf("%s.timeout %q is not a duration, for example 60s", key, generator.Timeout)
			}
			if parsed <= 0 {
				return fmt.Errorf("%s.timeout must be greater than zero", key)
			}
		}
	}
	return nil
}

// validateFences checks every [docs.fences.<lang>] table. A language no fence
// can match, an empty check command, and a bad timeout all fail at load, so a
// typo surfaces before a check runs.
func (c Config) validateFences() error {
	for _, lang := range c.Docs.FenceLangs() {
		key := "docs.fences." + lang
		fence := c.Docs.Fences[lang]
		if !ValidFenceLang(lang) {
			return fmt.Errorf(
				"%s: language must use lowercase letters, digits, underscores, pluses, and hyphens",
				key,
			)
		}
		if len(fence.Check) == 0 {
			return fmt.Errorf("%s.check must not be empty", key)
		}
		for i, arg := range fence.Check {
			if strings.TrimSpace(arg) == "" {
				return fmt.Errorf("%s.check[%d] must not be empty", key, i)
			}
		}
		if fence.Timeout != "" {
			parsed, err := time.ParseDuration(fence.Timeout)
			if err != nil {
				return fmt.Errorf("%s.timeout %q is not a duration, for example 60s", key, fence.Timeout)
			}
			if parsed <= 0 {
				return fmt.Errorf("%s.timeout must be greater than zero", key)
			}
		}
	}
	return nil
}

// validateVocabs checks every [docs.names.vocab.<name>] table. A name that no
// rule can report, a pattern that does not compile, an empty list command, and
// an unknown match mode all fail at load, so a typo surfaces before a check
// runs.
func (c Config) validateVocabs() error {
	for _, name := range SortedVocabNames(c.Docs.Names.Vocab) {
		key := "docs.names.vocab." + name
		vocab := c.Docs.Names.Vocab[name]
		if !validVocabName(name) {
			return fmt.Errorf("%s: vocabulary name must use lowercase letters, digits, and hyphens", key)
		}
		if strings.TrimSpace(vocab.Pattern) == "" {
			return fmt.Errorf("%s.pattern must not be empty", key)
		}
		if _, err := regexp.Compile(vocab.Pattern); err != nil {
			return fmt.Errorf("%s.pattern %q is not a regex: %w", key, vocab.Pattern, err)
		}
		if len(vocab.List) == 0 {
			return fmt.Errorf("%s.list must not be empty", key)
		}
		for i, arg := range vocab.List {
			if strings.TrimSpace(arg) == "" {
				return fmt.Errorf("%s.list[%d] must not be empty", key, i)
			}
		}
		switch vocab.MatchMode() {
		case VocabMatchExact, VocabMatchPrefix:
		default:
			return fmt.Errorf("%s.match must be exact or prefix, got %q", key, vocab.Match)
		}
		if vocab.Timeout != "" {
			parsed, err := time.ParseDuration(vocab.Timeout)
			if err != nil {
				return fmt.Errorf("%s.timeout %q is not a duration, for example 60s", key, vocab.Timeout)
			}
			if parsed <= 0 {
				return fmt.Errorf("%s.timeout must be greater than zero", key)
			}
		}
	}
	return nil
}

// vocabNamePattern matches the name in a docs.names.vocab table and in the
// rule it reports as. Lowercase keeps the rule name easy to scan.
var vocabNamePattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// validVocabName reports whether a name can be a vocabulary table and a rule
// suffix.
func validVocabName(name string) bool {
	return vocabNamePattern.MatchString(name)
}

// validateHighLevelDocs checks every [docs.high_level.<name>] table. An empty
// path turns a doc off; every other path must stay in the project, and two
// names must not share one file.
func (c Config) validateHighLevelDocs() error {
	paths := make(map[string]string, len(c.Docs.HighLevel))
	for _, name := range c.Docs.HighLevelNames() {
		doc := c.Docs.HighLevel[name]
		key := "docs.high_level." + name
		if strings.TrimSpace(name) == "" {
			return errors.New("docs.high_level has an empty doc name")
		}
		switch doc.Guard {
		case GuardFile, GuardEntries, GuardOff:
		default:
			return fmt.Errorf("%s.guard must be file, entries, or off, got %q", key, doc.Guard)
		}
		if doc.MaxProseLines < 0 {
			return fmt.Errorf("%s.max_prose_lines must not be negative", key)
		}
		if doc.MaxProseWords < 0 {
			return fmt.Errorf("%s.max_prose_words must not be negative", key)
		}
		if doc.MaxEntryWords < 0 {
			return fmt.Errorf("%s.max_entry_words must not be negative", key)
		}
		if doc.Path == "" {
			continue
		}
		if err := validateProjectPath(key+".path", doc.Path); err != nil {
			return err
		}
		cleaned := path.Clean(filepath.ToSlash(doc.Path))
		if other, ok := paths[cleaned]; ok {
			return fmt.Errorf(
				"%s.path %q is also used by docs.high_level.%s",
				key,
				doc.Path,
				other,
			)
		}
		paths[cleaned] = name
	}
	return nil
}

// ReleaseVersion returns the canonical vX.Y.Z form of have when it names a
// clean release: valid semantic version, no prerelease, and no build metadata.
// A development build, a pseudo-version, a dirty tree, or an empty value
// reports false. Init and the upgrade notice share this rule for "is this a
// release build".
func ReleaseVersion(have string) (string, bool) {
	version := "v" + strings.TrimPrefix(strings.TrimSpace(have), "v")
	if !semver.IsValid(version) || semver.Canonical(version) != version {
		return "", false
	}
	if semver.Prerelease(version) != "" || semver.Build(version) != "" {
		return "", false
	}
	return version, true
}

// ReleaseFloor returns the minor floor of a clean release version, in the form
// min_version wants: v0.4.2 and 0.4.2 both give 0.4.0. It reports false when
// have is not a clean release. A minor is the breaking boundary before 1.0, so
// a teammate one patch behind still runs while one on an older minor fails
// fast.
func ReleaseFloor(have string) (string, bool) {
	version, ok := ReleaseVersion(have)
	if !ok {
		return "", false
	}
	return strings.TrimPrefix(semver.MajorMinor(version), "v") + ".0", true
}

// RequireVersion fails when the binary is older than min_version. Builds with
// no valid semantic version are allowed so a binary Go cannot stamp still runs.
func (c Config) RequireVersion(have string) error {
	if c.MinVersion == "" || have == "" {
		return nil
	}
	minVersion := "v" + strings.TrimPrefix(c.MinVersion, "v")
	if !semver.IsValid(minVersion) {
		return fmt.Errorf("min_version %q is not a valid semantic version", c.MinVersion)
	}
	haveVersion := "v" + strings.TrimPrefix(have, "v")
	if !semver.IsValid(haveVersion) {
		return nil
	}
	if semver.Compare(haveVersion, minVersion) < 0 {
		return fmt.Errorf(
			"this repo needs good-vibes %s or newer (min_version in %s); you have %s. "+
				"Upgrade good-vibes, then run good-vibes update",
			strings.TrimPrefix(c.MinVersion, "v"),
			ProjectFile,
			have,
		)
	}
	return nil
}
