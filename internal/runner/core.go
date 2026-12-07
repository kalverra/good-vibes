package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/herdr"
)

// hcCommand runs one hc invocation. Both streams are kept because hc reports
// its errors as JSON on stderr with a non-zero exit.
type hcCommand func(ctx context.Context, args ...string) (stdout, stderr []byte, err error)

// coreClient is the herdr-core CLI surface this package uses.
type coreClient struct {
	command hcCommand
}

// coreEnvelope is the shape hc prints for an error.
type coreEnvelope struct {
	Error *coreError `json:"error"`
}

// coreError is one hc API error. The kind separates a missing terminal from a
// blocked one, which need different handling.
type coreError struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// Error renders the kind and message.
func (e *coreError) Error() string {
	if e.Kind == "" {
		return e.Message
	}
	return e.Kind + ": " + e.Message
}

// terminalInfo is the part of `hc get`'s terminal view this runner uses.
type terminalInfo struct {
	Address string            `json:"address"`
	Name    string            `json:"name"`
	Cwd     string            `json:"cwd"`
	State   string            `json:"state"`
	Labels  map[string]string `json:"labels"`
	Status  *terminalStatus   `json:"status"`
	PID     int               `json:"pid"`
	Turn    int               `json:"turn"`
}

// terminalStatus is the program's own OSC 7501 word.
type terminalStatus struct {
	State string `json:"state"`
}

// sendResult is the body of `hc send --wait --json`.
type sendResult struct {
	Wait *waitResult `json:"wait"`
}

// waitResult is one `hc wait --json` reply. ended false is a check-in, not the
// end of the turn.
type waitResult struct {
	Ended    bool   `json:"ended"`
	Reason   string `json:"reason"`
	Status   string `json:"status"`
	Terminal string `json:"terminal"`
	Turn     int    `json:"turn"`
}

const (
	// stopTimeout bounds the wait for a killed agent's terminal to finish.
	stopTimeout = 10 * time.Second
	// stopPoll is how often stop checks a killed terminal.
	stopPoll = 100 * time.Millisecond
)

// coreHost hosts each role's agent as a child terminal of the run terminal in
// the Herdr desktop app. A child appears as a sub-agent in the run's tab, and
// when a grid is set, non-warm agents are shown in their role's slot.
type coreHost struct {
	client   *coreClient
	terminal string
	worktree string
	runID    string
	change   string
	grid     *Grid
	turnEnd  *turnEnd
	ready    readyConfig
	warn     func(string, ...any)
}

// newCoreHost builds the desktop-app host for one run.
func newCoreHost(opts Options, target herdr.Target) (*coreHost, error) {
	if target.Terminal == "" {
		return nil, errors.New("herdr runner: the Herdr desktop app terminal is not set")
	}
	command := hcCommand(execHC)
	if opts.CoreCommand != nil {
		command = opts.CoreCommand
	}
	return &coreHost{
		client:   &coreClient{command: command},
		terminal: target.Terminal,
		worktree: opts.Worktree,
		runID:    opts.RunID,
		change:   opts.Change,
		grid:     opts.Grid,
		turnEnd:  newTurnEnd(opts.Settle),
		ready:    newReadyConfig(opts.Ready),
	}, nil
}

// place shows a role's live terminal in its grid slot.
func (h *coreHost) place(ctx context.Context, terminal, role string) error {
	if h.grid == nil {
		return nil
	}
	return h.grid.Show(ctx, role, terminal)
}

// hide closes the role's pane after a clean turn. The agent keeps running as a
// hidden sub-agent, so a conversation survives to the next turn.
func (h *coreHost) hide(ctx context.Context, role string) {
	if h.grid == nil {
		return
	}
	h.grid.Hide(ctx, role)
}

func (h *coreHost) warnOnce(format string, args ...any) {
	if h.warn != nil {
		h.warn(format, args...)
	}
}

// probe checks that hc answers for the run's terminal.
func (h *coreHost) probe(ctx context.Context) error {
	_, err := h.client.call(ctx, "get", h.terminal, "--json")
	return err
}

// get returns one agent by name. A missing or finished terminal is not found.
func (h *coreHost) get(ctx context.Context, name string) (agentInfo, bool, error) {
	args := []string{"get", name, "--json"}
	data, err := h.client.call(ctx, args...)
	if err != nil {
		if isNotFound(err) {
			return agentInfo{}, false, nil
		}
		return agentInfo{}, false, fmt.Errorf("look up agent %s: %w", name, err)
	}
	var terminal terminalInfo
	if err := decodeHC(args, data, &terminal); err != nil {
		return agentInfo{}, false, err
	}
	if terminal.State != "live" {
		return agentInfo{}, false, nil
	}
	info := h.info(name, terminal)
	if info.Status == statusError {
		return agentInfo{}, false, fmt.Errorf(
			"agent %s reported an error; inspect it and resume",
			name,
		)
	}
	return info, true, nil
}

// start runs the harness as a named child of the run terminal. No task is
// passed: the prompt stays in prompt, so a startup dialog is handled first.
func (h *coreHost) start(
	ctx context.Context,
	name string,
	role string,
	cmd harness.Command,
	harnessName string,
) (agentInfo, error) {
	return h.startWith(ctx, name, role, cmd, harnessName, "")
}

// startWarm starts a spare and labels it so the panel and the startup sweep can
// tell it from the role's live agent.
func (h *coreHost) startWarm(
	ctx context.Context,
	name string,
	role string,
	cmd harness.Command,
	harnessName string,
) (agentInfo, error) {
	return h.startWith(ctx, name, role, cmd, harnessName, "gv.warm=1")
}

// startWith hosts the harness as a named child and applies one extra label.
func (h *coreHost) startWith(
	ctx context.Context,
	name string,
	role string,
	cmd harness.Command,
	harnessName string,
	warm string,
) (agentInfo, error) {
	if cmd.Bin == "" {
		return agentInfo{}, fmt.Errorf("start %s as %s: no command", harnessName, name)
	}
	base, team := roleBaseTeam(role)
	args := []string{
		"run", "--bg", "--no-notify", "--json",
		"--name", name,
		"--cwd", h.worktree,
		"--label", "gv.run=" + h.runID,
		"--label", "gv.harness=" + harnessName,
		"--label", "gv.role=" + base,
	}
	if warm != "" {
		args = append(args, "--label", warm)
	}
	if h.change != "" {
		args = append(args, "--label", "gv.change="+h.change)
	}
	if team != "" {
		args = append(args, "--label", "gv.team="+team)
	}
	args = append(args, "--")
	// hc run takes no environment flags, so a command with extra variables
	// runs through env.
	if len(cmd.Env) > 0 {
		args = append(args, "env")
		args = append(args, cmd.Env...)
	}
	args = append(args, cmd.Bin)
	args = append(args, cmd.Args...)
	data, err := h.client.call(ctx, args...)
	if err != nil {
		return agentInfo{}, fmt.Errorf("start %s as %s: %w", harnessName, name, err)
	}
	var terminal terminalInfo
	if err := decodeHC([]string{"run"}, data, &terminal); err != nil {
		return agentInfo{}, err
	}
	if warm == "" && terminal.Address != "" {
		if err := h.place(ctx, terminal.Address, role); err != nil {
			h.warnOnce("place %s (%s): %v", role, name, err)
		}
	}
	info := h.info(name, terminal)
	if info.Kind == "" {
		info.Kind = harnessName
	}
	if info.Cwd == "" {
		info.Cwd = h.worktree
	}

	// The run reply says the terminal exists. Herdr can report it idle while
	// the program is still drawing its start screen, so wait for the screen to
	// settle before trusting the status. A startup dialog reports blocked.
	if err := h.awaitReady(ctx, name); err != nil {
		return agentInfo{}, err
	}
	live, ok, err := h.get(ctx, name)
	if err != nil {
		return agentInfo{}, err
	}
	if ok {
		info = live
		if info.Kind == "" {
			info.Kind = harnessName
		}
		// A program can report blocked while it logs in. Give that status a
		// moment to clear before the run stops on it.
		if info, err = h.confirmBlocked(ctx, name, info); err != nil {
			return agentInfo{}, err
		}
	}
	return info, nil
}

// expectTurn records the files that end this agent's current turn.
func (h *coreHost) expectTurn(name string, files harness.TurnFiles) {
	h.turnEnd.expectTurn(name, files)
}

// prompt submits a turn and waits for the agent to settle or block,
// including any background work the turn leaves running.
func (h *coreHost) prompt(ctx context.Context, name, text string) (agentInfo, error) {
	info, err := h.sendTurn(ctx, name, text)
	if err != nil {
		return agentInfo{}, err
	}
	return h.turnEnd.settle(ctx, h, name, info)
}

// sendTurn submits a turn and waits until Herdr reports it settled or
// blocked.
//
// A prompt sent while the agent is still starting can be lost, and then hc
// waits on a turn that never begins. The first wait is short. If it checks in
// with the agent idle and the turn counter unmoved, the prompt is sent once
// more; a second loss is an error.
func (h *coreHost) sendTurn(ctx context.Context, name, text string) (agentInfo, error) {
	baseline := 0
	if live, ok, err := h.get(ctx, name); err == nil && ok {
		baseline = live.Turn
	}
	for resent := false; ; resent = true {
		sent, err := h.send(ctx, name, text)
		if err != nil {
			return agentInfo{}, err
		}
		if sent.Wait == nil {
			return h.currentStatus(ctx, name)
		}
		wait := *sent.Wait
		if wait.Ended || wait.Reason == "not_started" || wait.Status == statusWorking {
			return h.waitLoop(ctx, name, wait)
		}
		lost, err := h.promptLost(ctx, name, baseline)
		if err != nil {
			return agentInfo{}, err
		}
		if !lost {
			return h.waitLoop(ctx, name, wait)
		}
		if resent {
			return agentInfo{}, fmt.Errorf(
				"agent %s never started the turn after two sends; inspect it and resume",
				name,
			)
		}
	}
}

// send runs one `hc send --wait`. Its check-in is capped by the delivery
// check, so a lost prompt shows up early instead of at the call timeout.
func (h *coreHost) send(ctx context.Context, name, text string) (sendResult, error) {
	args := []string{"send", "--wait", "--json"}
	if timeout := checkinTimeout(ctx, h.ready.deliveryCheck); timeout != "" {
		args = append(args, "--timeout", timeout)
	}
	args = append(args, name, text)
	data, err := h.client.call(ctx, args...)
	if err != nil {
		var apiErr *coreError
		if errors.As(err, &apiErr) && apiErr.Kind == statusBlocked {
			// The send was refused, so the prompt never reached the agent.
			// Report an unprompted block to resume once a person answers.
			return sendResult{}, errAgentBlocked
		}
		return sendResult{}, err
	}
	var sent sendResult
	if err := decodeHC([]string{"send"}, data, &sent); err != nil {
		return sendResult{}, err
	}
	return sent, nil
}

// promptLost reports whether the agent is idle with no new turn since the
// baseline, which means a sent prompt never reached it.
func (h *coreHost) promptLost(ctx context.Context, name string, baseline int) (bool, error) {
	info, ok, err := h.get(ctx, name)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, fmt.Errorf("agent %s disappeared after the prompt", name)
	}
	return info.Status == statusIdle && info.Turn <= baseline, nil
}

// wait waits for an agent to settle or block, including any background work
// it leaves running. An idle or done agent is settled from its current state;
// a working one is waited out first.
func (h *coreHost) wait(ctx context.Context, name string) (agentInfo, error) {
	info, ok, err := h.get(ctx, name)
	if err != nil {
		return agentInfo{}, err
	}
	if !ok {
		return agentInfo{}, fmt.Errorf("agent %s disappeared while waiting", name)
	}
	if info.Status == statusIdle || info.Status == statusDone {
		return h.turnEnd.settle(ctx, h, name, info)
	}
	info, err = h.waitTurn(ctx, name)
	if err != nil {
		return agentInfo{}, err
	}
	return h.turnEnd.settle(ctx, h, name, info)
}

// waitTurn waits until Herdr reports the current turn settled or blocked.
func (h *coreHost) waitTurn(ctx context.Context, name string) (agentInfo, error) {
	result, err := h.waitOnce(ctx, name)
	if err != nil {
		return agentInfo{}, err
	}
	return h.waitLoop(ctx, name, result)
}

// waitLoop follows check-in replies until the turn ends or the context runs
// out of time.
func (h *coreHost) waitLoop(
	ctx context.Context,
	name string,
	wait waitResult,
) (agentInfo, error) {
	for {
		info, done, err := h.finishWait(ctx, name, wait)
		if done && err == nil && info.Status == statusWorking {
			// hc can end a wait on news about an earlier turn while the agent
			// works on. That is not the end of this turn, so wait again after
			// a short pause instead of reporting the agent stuck.
			done = false
			if err := sleepCtx(ctx, h.turnEnd.poll); err != nil {
				return agentInfo{}, err
			}
		}
		if done {
			return info, err
		}
		if err := ctx.Err(); err != nil {
			return agentInfo{}, err
		}
		next, err := h.waitOnce(ctx, name)
		if err != nil {
			return agentInfo{}, err
		}
		wait = next
	}
}

// waitOnce asks hc to check in on one turn.
func (h *coreHost) waitOnce(ctx context.Context, name string) (waitResult, error) {
	args := []string{"wait", name, "--json"}
	if timeout := hcTimeout(ctx); timeout != "" {
		args = append(args, "--timeout", timeout)
	}
	data, err := h.client.call(ctx, args...)
	if err != nil {
		return waitResult{}, err
	}
	var wait waitResult
	if err := decodeHC([]string{"wait"}, data, &wait); err != nil {
		return waitResult{}, err
	}
	return wait, nil
}

// finishWait maps one wait reply. done is false for a timeout check-in.
func (h *coreHost) finishWait(
	ctx context.Context,
	name string,
	wait waitResult,
) (agentInfo, bool, error) {
	if wait.Reason == "not_started" {
		info, err := h.notStarted(ctx, name)
		return info, true, err
	}
	if !wait.Ended {
		return agentInfo{}, false, nil
	}
	status := strings.TrimSpace(wait.Status)
	if status == "" {
		if wait.Reason == "exit" {
			return agentInfo{}, true, fmt.Errorf(
				"agent %s exited before it settled; inspect it and resume",
				name,
			)
		}
		return agentInfo{}, true, fmt.Errorf(
			"agent %s did not report a status; inspect it and resume",
			name,
		)
	}
	if status == statusError {
		return agentInfo{}, true, fmt.Errorf(
			"agent %s reported an error; inspect it and resume",
			name,
		)
	}
	return agentInfo{Name: name, Status: status, Pane: wait.Terminal, Turn: wait.Turn}, true, nil
}

// notStarted reads the current status after a prompt that never started. A
// first-turn dialog is a block; anything else is an error.
func (h *coreHost) notStarted(ctx context.Context, name string) (agentInfo, error) {
	info, ok, err := h.get(ctx, name)
	if err != nil {
		return agentInfo{}, err
	}
	if ok && info.Status == statusBlocked {
		return info, nil
	}
	return agentInfo{}, fmt.Errorf(
		"agent %s did not start the turn; inspect it and resume",
		name,
	)
}

// currentStatus reads an agent's state after a send that returned no wait.
func (h *coreHost) currentStatus(ctx context.Context, name string) (agentInfo, error) {
	info, ok, err := h.get(ctx, name)
	if err != nil {
		return agentInfo{}, err
	}
	if !ok {
		return agentInfo{}, fmt.Errorf("agent %s disappeared after the prompt", name)
	}
	return info, nil
}

// read returns recent output from the agent's terminal. hc prints this as text
// rather than JSON, so it is returned as-is.
func (h *coreHost) read(ctx context.Context, name string, lines int) (string, error) {
	stdout, stderr, err := h.client.command(
		ctx,
		"read", name,
		"--lines", strconv.Itoa(lines),
	)
	if apiErr := coreErrorEnvelope(stderr); apiErr != nil {
		return "", apiErr
	}
	if err != nil {
		message := strings.TrimSpace(string(stderr))
		if message == "" {
			message = strings.TrimSpace(string(stdout))
		}
		if message == "" {
			return "", fmt.Errorf("hc read: %w", err)
		}
		return "", fmt.Errorf("hc read: %w: %s", err, message)
	}
	return string(stdout), nil
}

// stop ends the agent's program and removes its terminal so a new agent can
// take the name. hc only removes a finished terminal, so stop waits for the
// kill to land, bounded by stopTimeout.
func (h *coreHost) stop(ctx context.Context, name string) error {
	if err := h.client.run(ctx, "kill", name, "--json"); err != nil {
		if isNotFound(err) {
			return nil
		}
		return fmt.Errorf("kill agent %s: %w", name, err)
	}
	if err := h.waitFinished(ctx, name); err != nil {
		return err
	}
	if err := h.client.run(ctx, "rm", name, "--json"); err != nil && !isNotFound(err) {
		return fmt.Errorf("remove agent %s: %w", name, err)
	}
	return nil
}

// waitFinished polls until the terminal is no longer live or is gone.
func (h *coreHost) waitFinished(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, stopTimeout)
	defer cancel()
	args := []string{"get", name, "--json"}
	for {
		data, err := h.client.call(ctx, args...)
		if isNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("wait for agent %s to stop: %w", name, err)
		}
		var terminal terminalInfo
		if err := decodeHC(args, data, &terminal); err != nil {
			return err
		}
		if terminal.State != "live" {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("agent %s is still running after kill; close it and resume", name)
		case <-time.After(stopPoll):
		}
	}
}

// labelWarm sets an agent's gv.warm marker. Adopting a spare clears it, so the
// panel shows the agent as the role's own.
func (h *coreHost) labelWarm(ctx context.Context, name string, warm bool) error {
	value := "gv.warm=0"
	if warm {
		value = "gv.warm=1"
	}
	if err := h.client.run(ctx, "label", name, value, "--json"); err != nil {
		if isNotFound(err) {
			return nil
		}
		return fmt.Errorf("label agent %s: %w", name, err)
	}
	return nil
}

// lsTerminal is the part of `hc ls`'s view a sweep uses.
type lsTerminal struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	State   string `json:"state"`
}

// lsResult is the body of `hc ls --json`.
type lsResult struct {
	Terminals []lsTerminal `json:"terminals"`
}

// sweepWarm stops every warm agent this run left behind. A crash can leave one
// running, and its name would collide with the next spare.
func (h *coreHost) sweepWarm(ctx context.Context) error {
	args := []string{
		"ls", "--json",
		"--label", "gv.run=" + h.runID,
		"--label", "gv.warm=1",
	}
	data, err := h.client.call(ctx, args...)
	if err != nil {
		return fmt.Errorf("list warm agents: %w", err)
	}
	var list lsResult
	if err := decodeHC(args, data, &list); err != nil {
		return err
	}
	var errs []error
	for _, terminal := range list.Terminals {
		target := terminal.Name
		if target == "" {
			target = terminal.Address
		}
		if target == "" {
			continue
		}
		if err := h.stop(ctx, target); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// info maps a terminal onto the runner's shared agent view. Kind comes from the
// label the agent started with, so a wrong harness is still rejected.
func (h *coreHost) info(name string, terminal terminalInfo) agentInfo {
	info := agentInfo{
		Name: name,
		Cwd:  terminal.Cwd,
		Pane: terminal.Address,
		PID:  terminal.PID,
		Turn: terminal.Turn,
	}
	if info.Name == "" {
		info.Name = terminal.Name
	}
	if terminal.Labels != nil {
		info.Kind = terminal.Labels["gv.harness"]
	}
	if terminal.Status != nil {
		info.Status = strings.TrimSpace(terminal.Status.State)
	}
	return info
}

// call runs one hc command and returns its JSON body. An error can arrive on
// either stream, with or without a non-zero exit.
func (c *coreClient) call(ctx context.Context, args ...string) ([]byte, error) {
	stdout, stderr, runErr := c.command(ctx, args...)
	for _, data := range [][]byte{stdout, stderr} {
		data = bytes.TrimSpace(data)
		if len(data) == 0 {
			continue
		}
		var env coreEnvelope
		if json.Unmarshal(data, &env) != nil {
			continue
		}
		if env.Error != nil {
			return nil, env.Error
		}
		if runErr == nil {
			return data, nil
		}
	}
	if runErr != nil {
		message := strings.TrimSpace(string(stderr))
		if message == "" {
			message = truncateOutput(stdout)
		}
		if message == "" {
			return nil, fmt.Errorf("hc %s: %w", commandLabel(args), runErr)
		}
		return nil, fmt.Errorf("hc %s: %w: %s", commandLabel(args), runErr, message)
	}
	return nil, fmt.Errorf(
		"hc %s: expected a JSON result, got %q",
		commandLabel(args),
		truncateOutput(stdout),
	)
}

// run runs one hc command whose reply body is not needed. An error envelope
// on either stream, or a failed exit, is an error.
func (c *coreClient) run(ctx context.Context, args ...string) error {
	stdout, stderr, runErr := c.command(ctx, args...)
	for _, data := range [][]byte{stdout, stderr} {
		if apiErr := coreErrorEnvelope(data); apiErr != nil {
			return apiErr
		}
	}
	if runErr != nil {
		message := strings.TrimSpace(string(stderr))
		if message == "" {
			return fmt.Errorf("hc %s: %w", commandLabel(args), runErr)
		}
		return fmt.Errorf("hc %s: %w: %s", commandLabel(args), runErr, message)
	}
	return nil
}

// isNotFound reports an hc error for a terminal that does not exist.
func isNotFound(err error) bool {
	var apiErr *coreError
	return errors.As(err, &apiErr) && apiErr.Kind == "not_found"
}

// decodeHC decodes one reply and names the command when a field changes.
func decodeHC(args []string, data []byte, target any) error {
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("hc %s: decode result: %w", commandLabel(args), err)
	}
	return nil
}

// coreErrorEnvelope returns an hc API error from a stream, if it holds one.
func coreErrorEnvelope(data []byte) *coreError {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil
	}
	var env coreEnvelope
	_ = json.Unmarshal(data, &env)
	return env.Error
}

// checkinTimeout is hcTimeout capped at limit. A limit of zero or less keeps
// the deadline alone.
func checkinTimeout(ctx context.Context, limit time.Duration) string {
	full := hcTimeout(ctx)
	if limit <= 0 {
		return full
	}
	capSeconds := max(int((limit+time.Second-1)/time.Second), 1)
	if seconds, err := strconv.Atoi(full); err == nil && seconds < capSeconds {
		return full
	}
	return strconv.Itoa(capSeconds)
}

// hcTimeout turns a context deadline into hc's seconds check-in. No deadline
// keeps hc's own default.
func hcTimeout(ctx context.Context) string {
	deadline, ok := ctx.Deadline()
	if !ok {
		return ""
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return "1"
	}
	seconds := max(int((remaining+time.Second-1)/time.Second), 1)
	return strconv.Itoa(seconds)
}

// envWithout returns environ with every entry for key removed.
//
//nolint:unparam // key stays a parameter so the helper reads as a general filter
func envWithout(environ []string, key string) []string {
	prefix := key + "="
	out := make([]string, 0, len(environ))
	for _, entry := range environ {
		if strings.HasPrefix(entry, prefix) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

// hcEnviron returns the environment for one hc command. send and wait run
// without HC_TERMINAL_ID: herdr-core then treats the caller as ppid:<pid>, so
// it does not wrap the pasted prompt in an <hc from="..."> tag. Every other
// command keeps the inherited environment.
func hcEnviron(args, environ []string) []string {
	if len(args) > 0 && (args[0] == "send" || args[0] == "wait") {
		return envWithout(environ, "HC_TERMINAL_ID")
	}
	return environ
}

// execHC runs the hc binary. The context bounds both the CLI and the wait it
// performs.
func execHC(ctx context.Context, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, "hc", args...) //nolint:gosec // fixed binary and constructed args
	cmd.Env = hcEnviron(args, os.Environ())
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}
