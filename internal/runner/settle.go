package runner

import (
	"context"
	"os"
	"sync"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

// defaultSettlePoll is how often the turn-end loop checks the agent and the
// turn's files.
const defaultSettlePoll = time.Second

// SettleOptions tunes how the desktop-app host settles a turn on its done file.
// Zero values use the defaults.
type SettleOptions struct {
	// Poll is how often the loop checks the agent and the turn's files.
	Poll time.Duration
}

// turnEnd holds each agent's current turn files and the loop's poll interval.
// A turn ends when the agent writes its done file, or its block request.
type turnEnd struct {
	poll time.Duration

	mu    sync.Mutex
	files map[string]harness.TurnFiles
}

// newTurnEnd applies defaults to the options.
func newTurnEnd(opts SettleOptions) *turnEnd {
	end := &turnEnd{
		poll:  opts.Poll,
		files: map[string]harness.TurnFiles{},
	}
	if end.poll <= 0 {
		end.poll = defaultSettlePoll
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
// state and a way to wait out a turn it starts on its own.
type settleHost interface {
	get(ctx context.Context, name string) (agentInfo, bool, error)
	waitTurn(ctx context.Context, name string) (agentInfo, error)
}

// settle holds a finished turn until the agent writes its done file. The file
// must still be there one poll later, so a turn that wrote it and woke again is
// waited out. A block request ends the turn at once, and a blocked agent
// returns immediately.
func (t *turnEnd) settle(
	ctx context.Context,
	host settleHost,
	name string,
	info agentInfo,
) (agentInfo, error) {
	files, known := t.filesFor(name)
	for {
		switch info.Status {
		case statusBlocked:
			return info, nil
		case statusWorking:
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
				info, err = waitAfterWake(ctx, host, name, latest)
				if err != nil {
					return agentInfo{}, err
				}
				continue
			}
			return latest, nil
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
		info = latest
	}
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
