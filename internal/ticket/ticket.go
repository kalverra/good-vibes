// Package ticket fetches context for the tickets a change links to. A link is
// "<system>:<key>", and the [tickets.<system>] config table names an argv
// command that prints the ticket. Fetched text is untrusted input: it comes
// from an external system and only ever reaches a caller's output.
package ticket

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
)

// maxErrorText caps the stderr text an error message carries, so a chatty
// command does not flood the caller.
const maxErrorText = 500

// waitDelay bounds how long Wait waits for inherited pipes after the context
// kills a process. Without it, a child that leaves a grandchild holding stdout
// open can outlive its timeout.
const waitDelay = 2 * time.Second

// Runner runs one argv command and returns its standard output. Tests inject a
// fake, and nil means a real process.
type Runner func(ctx context.Context, argv []string) ([]byte, error)

// Fetcher fetches ticket context from configured systems.
type Fetcher struct {
	// Systems is the merged [tickets.*] config table.
	Systems map[string]config.TicketSystem
	// Run runs one command. Nil runs the argv with exec.CommandContext.
	run Runner
}

// Result is the outcome for one reference. A failed fetch sets Err and leaves
// Text empty, so one bad ticket never hides the rest.
type Result struct {
	Ref  string
	URL  string
	Text string
	Err  error
}

// Fetch fetches every reference in parallel and returns one result per
// reference, in the input order.
func (f Fetcher) Fetch(ctx context.Context, refs []change.TicketRef) []Result {
	results := make([]Result, len(refs))
	var wg sync.WaitGroup
	for i, ref := range refs {
		wg.Go(func() {
			results[i] = f.fetchOne(ctx, ref)
		})
	}
	wg.Wait()
	return results
}

// fetchOne resolves one reference. Every failure stays on this result.
func (f Fetcher) fetchOne(ctx context.Context, ref change.TicketRef) Result {
	result := Result{Ref: ref.String()}
	system, ok := f.Systems[ref.System]
	if !ok {
		result.Err = fmt.Errorf(
			"ticket system %q is not configured; add [tickets.%s] to config",
			ref.System,
			ref.System,
		)
		return result
	}
	if system.URL != "" {
		result.URL = strings.ReplaceAll(system.URL, config.TicketKeyPlaceholder, ref.Key)
	}
	if len(system.Fetch) == 0 {
		result.Err = fmt.Errorf(
			"ticket system %q has no fetch command; set fetch in [tickets.%s]",
			ref.System,
			ref.System,
		)
		return result
	}
	argv := make([]string, len(system.Fetch))
	for i, arg := range system.Fetch {
		argv[i] = strings.ReplaceAll(arg, config.TicketKeyPlaceholder, ref.Key)
	}
	timeout := system.TimeoutDuration()
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := f.runner()(runCtx, argv)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			result.Err = fmt.Errorf("fetch canceled: %w", ctx.Err())
		case errors.Is(runCtx.Err(), context.DeadlineExceeded):
			result.Err = fmt.Errorf("fetch timed out after %s", timeout)
		default:
			result.Err = err
		}
		return result
	}
	result.Text = truncate(string(out), system.OutputLimit())
	return result
}

// runner returns the injected runner or the real process runner.
func (f Fetcher) runner() Runner {
	if f.run != nil {
		return f.run
	}
	return execRunner
}

// execRunner runs argv with no shell, so a ticket key cannot inject a command.
// A non-zero exit is an error that carries the tail of stderr.
func execRunner(ctx context.Context, argv []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // argv is the user's own config, with no shell
	cmd.WaitDelay = waitDelay
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return nil, fmt.Errorf("%w: %s", err, clip(message, maxErrorText))
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// truncate caps text at limit bytes and marks the cut. It drops a partial UTF-8
// rune at the cut, so the result stays printable.
func truncate(text string, limit int) string {
	if limit <= 0 || len(text) <= limit {
		return text
	}
	cut := strings.ToValidUTF8(text[:limit], "")
	return cut + fmt.Sprintf("\n[truncated at %d bytes]\n", limit)
}

// clip shortens text to at most limit bytes, keeping the head.
func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[:limit] + "…"
}
