package runner

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

// An agent can end its turn while work it started is still running: a
// background shell job, or a timer that wakes it later. Herdr then reports the
// turn as done, and the run would verify while the agent keeps editing. The
// settle guard waits that out before a turn counts as finished.
//
// Two signals mark pending work:
//
//   - New processes. Descendants of the agent that were not there when this
//     process sent the prompt, such as a backgrounded test run. Helpers that
//     started with the agent, such as MCP servers, are in the baseline and
//     ignored. A turn settled after a resume has no baseline and skips this.
//   - The agent waking up. A timer is not a process, so the guard also watches
//     a short quiet window after the turn ends. If the agent starts working
//     again, or Herdr's turn counter moves, the guard waits for that turn too.
const (
	// defaultQuiet is how long an agent must stay settled, with no new
	// processes, before its turn counts as finished. It is the fallback when
	// the harness's own record cannot confirm the turn.
	defaultQuiet = 15 * time.Second
	// confirmedQuiet is how long an agent must stay settled once its harness
	// record confirms the turn ended.
	confirmedQuiet = 2 * time.Second
	// defaultSettlePoll is how often the guard checks the agent.
	defaultSettlePoll = time.Second
	// defaultBackgroundLimit bounds the wait for leftover processes, so a
	// helper the agent started lazily cannot hold a turn open forever.
	defaultBackgroundLimit = 10 * time.Minute
)

// SettleOptions tunes the settle guard. Zero values use the defaults.
type SettleOptions struct {
	// Quiet is how long an agent must stay settled before its turn counts as
	// finished. Negative turns the guard off.
	Quiet time.Duration
	// Confirmed is how long an agent must stay settled once its harness record
	// confirms the turn ended. Zero uses the default; negative disables the
	// shorter window.
	Confirmed time.Duration
	// Poll is how often the guard checks the agent.
	Poll time.Duration
	// BackgroundLimit bounds the wait for processes the turn left running.
	BackgroundLimit time.Duration
	// Processes lists every process as pid to parent pid. Nil runs ps.
	Processes func(ctx context.Context) (map[int]int, error)
}

// turnConfirmer is one agent turn's harness record check.
type turnConfirmer struct {
	ender   harness.TurnEnder
	dir     string
	session string
	since   time.Time
}

// settleGuard holds the guard's settings and each agent's process baseline.
type settleGuard struct {
	quiet     time.Duration
	confirmed time.Duration
	poll      time.Duration
	limit     time.Duration
	processes func(ctx context.Context) (map[int]int, error)
	stderr    io.Writer

	mu         sync.Mutex
	baseline   map[string]map[int]bool
	confirmers map[string]*turnConfirmer
	// confirmFailed remembers an agent whose record could not be read, so a
	// later prompt does not try it again and warn again.
	confirmFailed map[string]bool
	psWarned      bool
}

// newSettleGuard applies defaults to the options.
func newSettleGuard(opts SettleOptions, stderr io.Writer) *settleGuard {
	guard := &settleGuard{
		quiet:         opts.Quiet,
		confirmed:     opts.Confirmed,
		poll:          opts.Poll,
		limit:         opts.BackgroundLimit,
		processes:     opts.Processes,
		stderr:        stderr,
		baseline:      map[string]map[int]bool{},
		confirmers:    map[string]*turnConfirmer{},
		confirmFailed: map[string]bool{},
	}
	if guard.quiet == 0 {
		guard.quiet = defaultQuiet
	}
	switch {
	case guard.confirmed == 0:
		guard.confirmed = confirmedQuiet
	case guard.confirmed < 0:
		guard.confirmed = 0
	}
	if guard.poll <= 0 {
		guard.poll = defaultSettlePoll
	}
	if guard.limit <= 0 {
		guard.limit = defaultBackgroundLimit
	}
	if guard.processes == nil {
		guard.processes = psProcesses
	}
	return guard
}

// registerTurn records how to confirm an agent's prompted turn from its own
// record. A nil ender clears the check. Once a record read fails for an agent,
// that agent keeps the fallback window for the rest of the run.
func (g *settleGuard) registerTurn(
	name string,
	ender harness.TurnEnder,
	dir, session string,
	since time.Time,
) {
	if !g.enabled() {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if ender == nil || g.confirmFailed[name] {
		delete(g.confirmers, name)
		return
	}
	g.confirmers[name] = &turnConfirmer{
		ender:   ender,
		dir:     dir,
		session: session,
		since:   since,
	}
}

// confirms reports whether the agent's own record shows the prompted turn
// ended. A read error warns once per agent and leaves it on the fallback
// window, so a harness whose record cannot be read waits no longer than today.
func (g *settleGuard) confirms(name string) bool {
	g.mu.Lock()
	confirmer := g.confirmers[name]
	g.mu.Unlock()
	if confirmer == nil {
		return false
	}
	ended, ok, err := confirmer.ender.TurnEnded(confirmer.dir, confirmer.session, confirmer.since)
	if err != nil {
		g.mu.Lock()
		g.confirmFailed[name] = true
		delete(g.confirmers, name)
		g.mu.Unlock()
		g.warn("cannot confirm %s turn from its harness record: %v", name, err)
		return false
	}
	return ok && ended
}

// enabled reports whether the guard runs at all.
func (g *settleGuard) enabled() bool {
	return g.quiet > 0
}

// remember records the agent's descendants before a prompt, so the guard can
// tell new background work from long-lived helpers.
func (g *settleGuard) remember(ctx context.Context, name string, pid int) {
	if !g.enabled() || pid <= 0 {
		return
	}
	descendants, ok := g.descendants(ctx, pid)
	if !ok {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.baseline[name] = descendants
}

// pending returns the agent's descendants that started after the last
// prompt. Without a baseline, as after a resume, nothing counts: helpers the
// agent started with cannot be told apart from background work.
func (g *settleGuard) pending(ctx context.Context, name string, pid int) []int {
	g.mu.Lock()
	base, known := g.baseline[name]
	g.mu.Unlock()
	if pid <= 0 || !known {
		return nil
	}
	descendants, ok := g.descendants(ctx, pid)
	if !ok {
		return nil
	}
	var fresh []int
	for child := range descendants {
		if !base[child] {
			fresh = append(fresh, child)
		}
	}
	slices.Sort(fresh)
	return fresh
}

// descendants lists every process below pid. ok is false when the process
// list cannot be read; the guard then relies on the quiet window alone.
func (g *settleGuard) descendants(ctx context.Context, pid int) (map[int]bool, bool) {
	parents, err := g.processes(ctx)
	if err != nil {
		g.warnPS(err)
		return nil, false
	}
	children := map[int][]int{}
	for child, parent := range parents {
		children[parent] = append(children[parent], child)
	}
	found := map[int]bool{}
	queue := []int{pid}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for _, child := range children[next] {
			if !found[child] && child != pid {
				found[child] = true
				queue = append(queue, child)
			}
		}
	}
	return found, true
}

// warnPS reports once that background processes cannot be seen.
func (g *settleGuard) warnPS(err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.psWarned {
		return
	}
	g.psWarned = true
	g.warn("cannot list processes, so agent background jobs go unseen: %v", err)
}

// warn writes one warning line.
func (g *settleGuard) warn(format string, args ...any) {
	if g.stderr == nil {
		return
	}
	_, _ = fmt.Fprintf(g.stderr, "warning: "+format+"\n", args...)
}

// settleHost is what the guard needs from a host: the agent's live state and
// a way to wait out a turn it starts on its own.
type settleHost interface {
	get(ctx context.Context, name string) (agentInfo, bool, error)
	waitTurn(ctx context.Context, name string) (agentInfo, error)
}

// settle holds a finished turn until the agent has no new processes and stays
// settled for the quiet window. An agent that wakes up again is waited out,
// and the check starts over. A blocked agent returns at once.
func (g *settleGuard) settle(
	ctx context.Context,
	host settleHost,
	name string,
	info agentInfo,
) (agentInfo, error) {
	if !g.enabled() {
		return info, nil
	}
	for {
		if info.Status != statusIdle && info.Status != statusDone {
			return info, nil
		}
		latest, woke, err := g.watch(ctx, host, name, info)
		if err != nil || !woke {
			return latest, err
		}
		info, err = host.waitTurn(ctx, name)
		if err != nil {
			return agentInfo{}, err
		}
	}
}

// watch polls a settled agent. woke is true when the agent started another
// turn. Otherwise latest is the settled state once the agent has had no new
// processes for the quiet window, or a blocked state.
func (g *settleGuard) watch(
	ctx context.Context,
	host settleHost,
	name string,
	info agentInfo,
) (agentInfo, bool, error) {
	latest, ok, err := host.get(ctx, name)
	if err != nil || !ok {
		return info, false, err
	}
	turn := latest.Turn
	if info.Turn > 0 {
		turn = info.Turn
	}
	start := time.Now()
	quietSince := start
	warned := false
	for {
		switch {
		case latest.Status == statusWorking:
			return latest, true, nil
		case latest.Turn > 0 && turn > 0 && latest.Turn > turn:
			return latest, true, nil
		case latest.Status == statusBlocked:
			return latest, false, nil
		}
		jobs := g.pending(ctx, name, latest.PID)
		now := time.Now()
		switch {
		case len(jobs) > 0 && now.Sub(start) < g.limit:
			quietSince = now
		case len(jobs) > 0 && !warned:
			warned = true
			g.warn("%s left processes %s running past %s; continuing without them",
				name, pidList(jobs), g.limit)
		default:
			window := g.quiet
			if len(jobs) == 0 && g.confirmed > 0 && g.confirms(name) {
				window = g.confirmed
			}
			if now.Sub(quietSince) >= window {
				return latest, false, nil
			}
		}
		select {
		case <-ctx.Done():
			return agentInfo{}, false, ctx.Err()
		case <-time.After(g.poll):
		}
		next, ok, err := host.get(ctx, name)
		if err != nil {
			return agentInfo{}, false, err
		}
		if !ok {
			return latest, false, nil
		}
		if next.PID == 0 {
			next.PID = latest.PID
		}
		latest = next
	}
}

// pidList renders process ids for a warning.
func pidList(pids []int) string {
	parts := make([]string, 0, len(pids))
	for _, pid := range pids {
		parts = append(parts, strconv.Itoa(pid))
	}
	return strings.Join(parts, ", ")
}

// psProcesses lists every process as pid to parent pid. ps prints the same
// columns on macOS and Linux.
func psProcesses(ctx context.Context) (map[int]int, error) {
	out, err := exec.CommandContext(ctx, "ps", "-A", "-o", "pid=,ppid=").Output()
	if err != nil {
		return nil, fmt.Errorf("ps: %w", err)
	}
	return parsePS(out), nil
}

// parsePS reads "pid ppid" lines. Lines that do not parse are skipped.
func parsePS(out []byte) map[int]int {
	parents := map[int]int{}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 {
			continue
		}
		pid, errPID := strconv.Atoi(fields[0])
		ppid, errPPID := strconv.Atoi(fields[1])
		if errPID != nil || errPPID != nil {
			continue
		}
		parents[pid] = ppid
	}
	return parents
}

// sleepCtx waits for d or until the context ends.
func sleepCtx(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
