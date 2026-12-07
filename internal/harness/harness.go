// Package harness starts agent sessions and hides how each harness takes its
// prompt, model, permissions, and session id.
package harness

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Mode says whether the user watches the session or the caller waits for a
// turn to finish. The zero value leaves the terminal attached.
type Mode int

const (
	// Interactive attaches the terminal so a person can watch and step in.
	Interactive Mode = iota
	// Batch runs one turn without a terminal and exits when it ends.
	Batch
)

// String renders the mode as config and prompts spell it.
func (m Mode) String() string {
	if m == Batch {
		return "batch"
	}
	return "interactive"
}

// Permissions is what a role may do with files and shell commands. The zero
// value is the worker default: edits and shell, with the harness's own checks.
type Permissions int

const (
	// Edit allows file edits and shell commands.
	Edit Permissions = iota
	// ReadOnly allows reads and safe commands, but no edits.
	ReadOnly
	// Yolo skips the harness's permission checks. Callers opt in explicitly.
	Yolo
)

// String renders the level as config and prompts spell it.
func (p Permissions) String() string {
	switch p {
	case ReadOnly:
		return "read-only"
	case Yolo:
		return "yolo"
	default:
		return "edit"
	}
}

// Step says which orchestrated step a request serves. Adapters and runners
// ignore it; it lets a caller's fake tell turns apart without reading Prompt.
type Step struct {
	// Kind names the step, for example "task" or "handoff". The orchestrator
	// owns the vocabulary; the harness package only carries it.
	Kind string
	// Phase is the phase the step belongs to, or 0 when the step is not
	// phase-scoped, such as a final gate turn.
	Phase int
	// Task is the task number the prompt shows, or 0 for phase-level steps.
	Task int
	// Output is the file the turn must write, a verdict or handoff, or "" when
	// the turn writes no required file.
	Output string
}

// TurnFiles are the files an agent writes to end a hosted turn.
type TurnFiles struct {
	// Done is written last, once all the turn's work has finished. Its
	// existence ends the turn; its contents are not parsed.
	Done string
	// Block is the block request. Writing it also ends the turn, and the lane
	// reports the turn as blocked.
	Block string
}

// Request is one session request. Dir and Prompt are required. A nil stream
// leaves the harness attached to the terminal.
type Request struct {
	Dir    string
	Prompt string
	// System is role text that stays byte-identical for every turn of one
	// agent in a run: role rules, a verdict format, and the review standards.
	// Claude carries it in --append-system-prompt; every other adapter prepends
	// it to the first prompt of a fresh session, and a hosted runner restarts an
	// agent whose system text changed.
	System string
	// Mode selects an interactive session or a single batch turn.
	Mode Mode
	// Model overrides the harness default when non-empty.
	Model string
	// Effort asks for a harness reasoning level, such as high or max. Claude
	// maps it to --effort, OpenCode attaches it to --model as a #variant in
	// batch mode, and generic expands it as {effort}. An adapter without the
	// notion ignores it; SupportsEffort reports which ones honor it.
	Effort string
	// Session resumes an earlier conversation when non-empty.
	Session string
	// SessionPin asks Start to open a session with this id, so a host can
	// find the session's log later. Empty means the harness picks.
	SessionPin string
	// Permissions selects how much the session may do.
	Permissions Permissions
	// Role identifies the orchestrated role, for example worker or reviewer-1.
	// Runners that host sessions in a terminal use it to keep one agent per role.
	Role string
	// Step names the orchestrated step this request serves. Runners ignore it.
	Step Step
	// ResumePending reports that Role's last turn was still running when the run
	// stopped. A hosting runner waits for that turn instead of sending Prompt again.
	ResumePending bool
	// Turn names the files a hosted turn writes to end. Headless adapters ignore
	// it, and a host that does not support done files leaves the prompt alone.
	Turn   TurnFiles
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// BlockRequest is what an agent writes when it needs a person before the turn
// can finish. Question is required; Remedy names a concrete next action.
type BlockRequest struct {
	Question string `json:"question"`
	Remedy   string `json:"remedy,omitempty"`
}

// Result is how a session ended. ExitCode is zero for a clean exit. Session is
// the id the harness reported, for the next request to resume.
type Result struct {
	ExitCode int
	Session  string
	// Usage is the spend the harness recorded for this turn, summed across
	// models. A headless adapter streams usage through its narrator instead and
	// leaves it nil, so the turn is never counted twice.
	Usage *Usage
	// ByModel is the turn's spend split by model, each entry priced and labeled
	// with its Model. When set, its entries sum to Usage, and a caller records
	// them instead of Usage so the turn is never counted twice.
	ByModel []Usage
	// Commands are the shell commands this turn ran, in order, for a hosted
	// harness that records them. A harness without a command log leaves it nil.
	Commands []CommandRun
	// Blocked reports that the agent is waiting for a person. A hosted adapter
	// holds the turn in place while someone answers; a headless turn stops the
	// run. ResumePending continues the same turn.
	Blocked bool
	// Prompted reports that Blocked happened after the prompt was submitted.
	// A turn that blocked before its prompt was sent has Prompted false, so a
	// resume sends the prompt once the agent is free.
	Prompted bool
	// Agent names the agent or pane a person should look at when Blocked.
	Agent string
	// BlockRequest is the explicit request an agent wrote for this turn. The
	// caller that prepares the request path fills it; adapters leave it nil.
	BlockRequest *BlockRequest
}

// Options are the per-harness settings from config.
type Options struct {
	// Tiers maps abstract tier names such as "top" to harness models.
	Tiers map[string]string
	// Command is the argv template for the generic adapter.
	Command []string
	// ReadOnlyAgent names the harness agent or mode a reviewer uses when the
	// harness has no read-only flag of its own.
	ReadOnlyAgent string
}

// Model resolves a tier name to a model. An unknown or empty tier returns an
// empty model, which adapters treat as "use the harness default".
func (o Options) Model(tier string) string {
	if tier == "" {
		return ""
	}
	return o.Tiers[tier]
}

// Adapter starts sessions for one harness.
type Adapter interface {
	// Name is the configured name, for example "claude".
	Name() string
	// Run starts a session and blocks until it ends. A session that cannot
	// start returns an error; a non-zero exit is reported in Result.
	Run(ctx context.Context, req Request) (Result, error)
}

// SessionProbe reports whether a request carrying session would continue that
// conversation rather than start a new one. A hosted adapter answers false once
// its live agent is gone; a headless adapter answers true because a resume flag
// rebuilds the conversation in a new process.
type SessionProbe interface {
	Resumes(session string) bool
}

// SystemPrompt is an adapter whose Start command carries Request.System in the
// session itself. A hosted runner leaves the first prompt alone for such an
// adapter; every other adapter gets System prepended to a fresh conversation's
// first prompt.
type SystemPrompt interface {
	// SystemInStart reports whether Start passes Request.System.
	SystemInStart() bool
}

// Command is one harness argv ready to execute.
type Command struct {
	Bin  string
	Args []string
	// Env holds extra KEY=value variables on top of the inherited environment.
	// Nil inherits only.
	Env []string
	// Warning reports a request setting the command cannot carry, such as a
	// model the interactive UI has no flag for. A hosting runner shows it once.
	Warning string
}

// Starter builds the command that starts or resumes an interactive session
// without a prompt. A runner that hosts agents in a terminal, such as Herdr,
// uses it instead of Run. A harness without Starter cannot be hosted that way.
type Starter interface {
	Start(req Request) (Command, error)
}

// Holder is an adapter whose agent lives in a pane a person can answer. The
// orchestrator checks for it with a type assertion, the same way it uses
// Starter, so a headless adapter never holds a turn.
type Holder interface {
	// Unblocked waits until the agent no longer reports blocked, or ctx ends.
	Unblocked(ctx context.Context) error
	// AnswerStarted waits until the person's answer starts a new turn. It
	// records the question turn's counter first, so the question itself is
	// never mistaken for the answer.
	AnswerStarted(ctx context.Context) error
	// Answered settles the answer turn a person started and returns its
	// result. A caller settles it under the run's own context, not the hold
	// deadline, so a live answer turn is never cut off.
	Answered(ctx context.Context, req Request) (Result, error)
}

// Discoverer lists the models a harness can run. Adapters that cannot list
// their models do not implement it, and callers fall back to the config tiers.
type Discoverer interface {
	Models(ctx context.Context) ([]string, error)
}

// Ledger reads a hosted session's own record of spend, keyed by model. An
// empty session asks a harness that can discover one for the newest session in
// dir; a harness that needs the pin returns nothing. The returned id says which
// session was read, so a caller can spot a switch. A total sets HasCost only
// when the harness itself recorded the cost.
type Ledger interface {
	SessionUsage(dir, session string) (totals map[string]Usage, id string, err error)
}

// CommandRun is one shell command a hosted session ran, with the time its tool
// spent running it.
type CommandRun struct {
	Command    string
	DurationMS int64
}

// CommandLog reads a hosted session's shell commands in order. It is optional,
// like Ledger: a harness that records no command timings leaves the turn's
// time unsplit.
type CommandLog interface {
	SessionCommands(dir, session string) (commands []CommandRun, err error)
}

// ErrUnsupported reports a harness name this release does not know.
var ErrUnsupported = errors.New("unsupported harness")

// Names lists the built-in adapter names, sorted.
func Names() []string {
	return []string{"agy", "claude", "generic", "opencode"}
}

// SupportsEffort reports whether a harness forwards a separate effort setting.
// Antigravity encodes effort in its model slugs, so a role there keeps the
// level in the slug and leaves Request.Effort alone. An unknown harness is not
// supported here either.
func SupportsEffort(name string) bool {
	switch name {
	case "claude", "opencode", "generic":
		return true
	default:
		return false
	}
}

// Binary returns the executable a harness runs, so discovery can probe PATH.
// The generic adapter uses the first element of its command template.
func Binary(name string, opts Options) (string, error) {
	switch name {
	case "claude", "opencode", "agy":
		return name, nil
	case "generic":
		if len(opts.Command) == 0 {
			return "", errors.New("generic harness needs harness.generic.command; set an argv template")
		}
		return opts.Command[0], nil
	default:
		return "", fmt.Errorf("%w %q", ErrUnsupported, name)
	}
}

// Lookup returns the adapter for a configured harness name.
func Lookup(name string, opts Options) (Adapter, error) {
	switch name {
	case "claude":
		return claudeAdapter{opts: opts}, nil
	case "opencode":
		return &opencodeAdapter{opts: opts}, nil
	case "agy":
		return agyAdapter{opts: opts}, nil
	case "generic":
		return genericAdapter{command: opts.Command}, nil
	default:
		return nil, fmt.Errorf(
			"%w %q: supported harnesses are agy, claude, generic, opencode",
			ErrUnsupported,
			name,
		)
	}
}
