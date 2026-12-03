package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

// Defaults for the turn-end loop.
const (
	// defaultSettlePoll is how often the turn-end loop checks the agent and
	// the turn's files.
	defaultSettlePoll = time.Second
	// defaultNudgeAfter is how long an agent may sit idle without either file
	// before it is asked to write the done file.
	defaultNudgeAfter = 3 * time.Minute
	// defaultMaxNudges is how many nudges one turn gets before it fails.
	defaultMaxNudges = 5
)

// errNoDoneFile reports that a turn sat idle through its nudge cap without
// writing the done file. The error names the agent, file, and nudge count; the
// role wrapper adds the role.
var errNoDoneFile = errors.New("turn ended without a done file")

// SettleOptions tunes how the desktop-app host settles a turn on its done file.
// Zero values use the defaults.
type SettleOptions struct {
	// Poll is how often the loop checks the agent and the turn's files.
	Poll time.Duration
	// NudgeAfter is how long an agent may sit idle without either file before
	// the loop sends it a nudge turn. Zero uses three minutes.
	NudgeAfter time.Duration
	// MaxNudges is how many nudges one turn gets before it fails with
	// errNoDoneFile. Zero uses five. Negative settles at the first idle state
	// instead of waiting for the file.
	MaxNudges int
}

// turnEnd holds each agent's current turn files and the loop's settings. A turn
// ends when the agent writes its done file, or its block request.
type turnEnd struct {
	poll       time.Duration
	nudgeAfter time.Duration
	maxNudges  int
	// warn writes one line per nudge. Nil is silent.
	warn func(string, ...any)
	// now is the idle clock. Tests replace it.
	now func() time.Time

	mu    sync.Mutex
	files map[string]harness.TurnFiles
}

// newTurnEnd applies defaults to the options.
func newTurnEnd(opts SettleOptions) *turnEnd {
	end := &turnEnd{
		poll:       opts.Poll,
		nudgeAfter: opts.NudgeAfter,
		maxNudges:  opts.MaxNudges,
		now:        time.Now,
		files:      map[string]harness.TurnFiles{},
	}
	if end.poll <= 0 {
		end.poll = defaultSettlePoll
	}
	if end.nudgeAfter <= 0 {
		end.nudgeAfter = defaultNudgeAfter
	}
	if end.maxNudges == 0 {
		end.maxNudges = defaultMaxNudges
	}
	return end
}

// expectTurn records the files that end an agent's current turn. A host without
// a registration settles at the first idle state, which is what the multiplexer
// and tests that drive the host directly do.
func (t *turnEnd) expectTurn(name string, files harness.TurnFiles) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.files[name] = files
}

// filesFor returns the files that end an agent's turn.
func (t *turnEnd) filesFor(name string) (harness.TurnFiles, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	files, ok := t.files[name]
	return files, ok
}

// settleHost is what the turn-end loop needs from a host: the agent's live
// state, a way to wait out a turn it starts on its own, and a way to send the
// nudge as a new turn.
type settleHost interface {
	get(ctx context.Context, name string) (agentInfo, bool, error)
	waitTurn(ctx context.Context, name string) (agentInfo, error)
	sendTurn(ctx context.Context, name, text string) (agentInfo, error)
}

// settle holds a finished turn until the agent writes its done file. The file
// must still be there one poll later, so a turn that wrote it and woke again is
// waited out. A block request ends the turn at once, and a blocked agent
// returns immediately.
//
// An agent that sits idle for NudgeAfter without either file is sent the nudge
// as a new turn. Every nudge warns once, and MaxNudges exhaustion returns
// errNoDoneFile. Work or a moved turn resets the idle clock, so an agent woken
// by its own background job is never nudged mid-work.
func (t *turnEnd) settle(
	ctx context.Context,
	host settleHost,
	name string,
	info agentInfo,
) (agentInfo, error) {
	files, known := t.filesFor(name)
	nudges := 0
	idleSince := time.Time{}
	for {
		switch info.Status {
		case statusBlocked:
			return info, nil
		case statusWorking:
			idleSince = time.Time{}
			latest, err := host.waitTurn(ctx, name)
			if err != nil {
				return agentInfo{}, err
			}
			info = latest
			continue
		case statusIdle, statusDone:
		default:
			return info, nil
		}
		if !known {
			return info, nil
		}
		if fileExists(files.Block) {
			return info, nil
		}
		if fileExists(files.Done) {
			// The file appears before the agent stops working on what it
			// wrote, so the confirming poll comes one interval later, never
			// at once.
			if err := sleepCtx(ctx, t.poll); err != nil {
				return agentInfo{}, err
			}
			latest, ok, err := host.get(ctx, name)
			if err != nil {
				return agentInfo{}, err
			}
			if !ok {
				return info, nil
			}
			if latest.PID == 0 {
				latest.PID = info.PID
			}
			if woke(latest, info) {
				idleSince = time.Time{}
				info, err = waitAfterWake(ctx, host, name, latest)
				if err != nil {
					return agentInfo{}, err
				}
				continue
			}
			return latest, nil
		}
		if t.maxNudges < 0 {
			return info, nil
		}
		if idleSince.IsZero() {
			idleSince = t.now()
		}
		if t.now().Sub(idleSince) >= t.nudgeAfter {
			if nudges >= t.maxNudges {
				return agentInfo{}, fmt.Errorf(
					"%w: agent %s never wrote %s after %d nudges; inspect it and resume",
					errNoDoneFile,
					name,
					files.Done,
					nudges,
				)
			}
			nudges++
			if t.warn != nil {
				t.warn("nudge %s for %s (%d of %d)", name, files.Done, nudges, t.maxNudges)
			}
			latest, err := host.sendTurn(ctx, name, nudgePrompt(files.Done))
			if err != nil {
				return agentInfo{}, err
			}
			idleSince = time.Time{}
			info = latest
			continue
		}
		if err := sleepCtx(ctx, t.poll); err != nil {
			return agentInfo{}, err
		}
		latest, ok, err := host.get(ctx, name)
		if err != nil {
			return agentInfo{}, err
		}
		if !ok {
			return info, nil
		}
		if latest.PID == 0 {
			latest.PID = info.PID
		}
		if woke(latest, info) {
			idleSince = time.Time{}
		}
		info = latest
	}
}

// nudgeSection asks an idle agent to say what it is waiting on and write the
// done file.
const nudgeSection = `## The turn is still open

You have not written the done file. If something you started is still running, check it, and end your turn again once it finishes. Otherwise, write this file now with one line saying what you did:
%s
`

// nudgePrompt builds the turn sent to an idle agent.
func nudgePrompt(path string) string {
	return fmt.Sprintf(nudgeSection, path)
}

// waitAfterWake waits out a turn that started after the done file appeared.
func waitAfterWake(
	ctx context.Context,
	host settleHost,
	name string,
	info agentInfo,
) (agentInfo, error) {
	if info.Status == statusWorking {
		return info, nil
	}
	return host.waitTurn(ctx, name)
}

// woke reports whether an agent started another turn since info.
func woke(latest, info agentInfo) bool {
	if latest.Status == statusWorking {
		return true
	}
	return latest.Turn > 0 && info.Turn > 0 && latest.Turn > info.Turn
}

// fileExists reports whether a turn file was written. An empty path is never a
// file.
func fileExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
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
