package runner

import (
	"context"
	"strings"
	"time"
)

const (
	// defaultStartQuiet is how long a new agent's screen must hold still
	// before the agent counts as ready for its first prompt.
	defaultStartQuiet = 3 * time.Second
	// defaultStartLimit bounds the wait for a new agent's screen to settle.
	defaultStartLimit = 30 * time.Second
	// defaultReadyPoll is how often the screen is read while waiting.
	defaultReadyPoll = 250 * time.Millisecond
	// defaultDeliveryCheck is how long the first wait after a send runs before
	// the runner checks that the prompt reached the agent.
	defaultDeliveryCheck = 30 * time.Second
	// defaultBlockedGrace is how long a new agent may report blocked before the
	// runner believes it. A real startup dialog stays up; a program that is
	// still logging in or loading clears on its own.
	defaultBlockedGrace = 10 * time.Second
	// readyLines is how much of the screen is compared between reads.
	readyLines = 40
)

// ReadyOptions tunes how the desktop-app host decides an agent can take a
// prompt. Zero values use the defaults; a negative duration turns that check
// off.
type ReadyOptions struct {
	// StartQuiet is how long a new agent's screen must stay unchanged.
	StartQuiet time.Duration
	// StartLimit bounds the wait for the screen to settle. The prompt is sent
	// when it runs out, and the delivery check covers a lost one.
	StartLimit time.Duration
	// Poll is how often the screen is read.
	Poll time.Duration
	// DeliveryCheck is how long the first wait after a send runs before the
	// runner checks that the turn began.
	DeliveryCheck time.Duration
	// BlockedGrace is how long a new agent's blocked status must hold before
	// it counts as a startup dialog. Turning off the start wait with a
	// negative StartQuiet turns this off too.
	BlockedGrace time.Duration
}

// readyConfig holds ReadyOptions with defaults applied.
type readyConfig struct {
	startQuiet    time.Duration
	startLimit    time.Duration
	poll          time.Duration
	deliveryCheck time.Duration
	blockedGrace  time.Duration
}

func newReadyConfig(opts ReadyOptions) readyConfig {
	config := readyConfig{
		startQuiet:    opts.StartQuiet,
		startLimit:    opts.StartLimit,
		poll:          opts.Poll,
		deliveryCheck: opts.DeliveryCheck,
		blockedGrace:  opts.BlockedGrace,
	}
	if config.startQuiet == 0 {
		config.startQuiet = defaultStartQuiet
	}
	if config.startLimit <= 0 {
		config.startLimit = defaultStartLimit
	}
	if config.poll <= 0 {
		config.poll = defaultReadyPoll
	}
	if config.deliveryCheck == 0 {
		config.deliveryCheck = defaultDeliveryCheck
	}
	if config.blockedGrace == 0 {
		config.blockedGrace = defaultBlockedGrace
	}
	return config
}

// awaitReady waits for a new agent's screen to stop changing. Herdr reports an
// agent idle as soon as it starts, before its program can take input, so the
// status alone is not a ready signal. A blocked agent returns at once, since a
// person has to answer it. Read errors and the limit end the wait without
// failing: the delivery check catches a prompt that still gets lost.
func (h *coreHost) awaitReady(ctx context.Context, name string) error {
	if h.ready.startQuiet <= 0 {
		return nil
	}
	deadline := time.Now().Add(h.ready.startLimit)
	var last string
	stableSince := time.Now()
	for {
		text, err := h.read(ctx, name, readyLines)
		if err != nil {
			return nil //nolint:nilerr // best effort; the delivery check is the backstop
		}
		now := time.Now()
		if text != last || strings.TrimSpace(text) == "" {
			last = text
			stableSince = now
		}
		if now.Sub(stableSince) >= h.ready.startQuiet || now.After(deadline) {
			return nil
		}
		if info, ok, err := h.get(ctx, name); err == nil && ok && info.Status == statusBlocked {
			return nil
		}
		if err := sleepCtx(ctx, h.ready.poll); err != nil {
			return err
		}
	}
}

// confirmBlocked re-reads a new agent that reports blocked. Some programs, such
// as Antigravity, report blocked until their login finishes, and a slow token
// refresh can hold that for seconds. The status is returned as soon as it
// clears; one that outlasts the grace is a real dialog. A read error returns the
// status it was given, so a failing hc still surfaces as the block.
func (h *coreHost) confirmBlocked(ctx context.Context, name string, info agentInfo) (agentInfo, error) {
	if info.Status != statusBlocked || h.ready.startQuiet <= 0 || h.ready.blockedGrace <= 0 {
		return info, nil
	}
	deadline := time.Now().Add(h.ready.blockedGrace)
	for time.Now().Before(deadline) {
		if err := sleepCtx(ctx, h.ready.poll); err != nil {
			return agentInfo{}, err
		}
		live, ok, err := h.get(ctx, name)
		if err != nil || !ok {
			return info, nil //nolint:nilerr // the caller's next call reports the real problem
		}
		if live.Status != statusBlocked {
			return live, nil
		}
		info = live
	}
	return info, nil
}
