package runner

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

const (
	// warmSweepTimeout bounds the startup sweep of a crashed run's spares.
	warmSweepTimeout = time.Minute
	// warmStopTimeout bounds a background stop of the agent a warm spare
	// replaces.
	warmStopTimeout = 15 * time.Second
)

// warmHost is the Herdr surface a warm spare needs. The legacy multiplexer has
// none, so its Warm is a no-op.
type warmHost interface {
	// startWarm hosts the command as a spare named agent, labeled gv.warm=1.
	startWarm(ctx context.Context, name, role string, cmd harness.Command, harnessName string) (agentInfo, error)
	// labelWarm sets gv.warm on an agent. False marks it as a live role agent.
	labelWarm(ctx context.Context, name string, warm bool) error
	// sweepWarm stops every gv.warm=1 agent the run left behind.
	sweepWarm(ctx context.Context) error
}

// warmSpare is one agent started ahead of the turn that will use it. Its fields
// are written before ready closes, so a reader that waits on ready sees them
// without a lock.
type warmSpare struct {
	role  string
	name  string
	spec  spareSpec
	pin   string
	ready chan struct{}
	info  agentInfo
	err   error
	// adopted is guarded by Runner.warmMu.
	adopted bool
}

// spareSpec is what a spare was started with. A turn adopts a spare only when
// all of it matches, so the conversation starts exactly as a fresh one would.
type spareSpec struct {
	harness     string
	model       string
	system      string
	effort      string
	permissions harness.Permissions
	bin         string
	args        []string
	env         []string
}

// equal reports whether two start specs build the same agent.
func (s spareSpec) equal(other spareSpec) bool {
	return s.harness == other.harness &&
		s.model == other.model &&
		s.system == other.system &&
		s.effort == other.effort &&
		s.permissions == other.permissions &&
		s.bin == other.bin &&
		slices.Equal(s.args, other.args) &&
		slices.Equal(s.env, other.env)
}

// specFor builds the start spec a request would use with pin.
func specFor(
	inner harness.Adapter,
	starter harness.Starter,
	req harness.Request,
	pin string,
) (spareSpec, harness.Command, error) {
	command, err := starter.Start(harness.Request{
		Dir:         req.Dir,
		Model:       req.Model,
		System:      req.System,
		Effort:      req.Effort,
		SessionPin:  pin,
		Permissions: req.Permissions,
		Role:        req.Role,
	})
	if err != nil {
		return spareSpec{}, harness.Command{}, err
	}
	return spareSpec{
		harness:     inner.Name(),
		model:       req.Model,
		system:      req.System,
		effort:      req.Effort,
		permissions: req.Permissions,
		bin:         command.Bin,
		args:        slices.Clone(command.Args),
		env:         slices.Clone(command.Env),
	}, command, nil
}

// Warm starts an agent under the role's alternate name, so the next turn that
// needs a fresh session can adopt it instead of waiting for a start. It never
// fails the run: an error leaves the next turn to start an agent as before.
// Calling it again for a role that already has a spare does nothing.
func (r *Runner) Warm(
	_ context.Context,
	role string,
	inner harness.Adapter,
	req harness.Request,
) {
	if role == "" {
		return
	}
	warmer, ok := r.host.(warmHost)
	if !ok {
		return
	}
	starter, ok := inner.(harness.Starter)
	if !ok {
		return
	}
	req.Role = role
	if req.Dir == "" {
		req.Dir = r.worktree
	}
	pin := ""
	if _, ok := inner.(harness.Ledger); ok {
		pin = newSessionPin()
	}
	spec, command, err := specFor(inner, starter, req, pin)
	if err != nil {
		return
	}

	r.warmMu.Lock()
	if r.warmClosed || r.spares[role] != nil {
		r.warmMu.Unlock()
		return
	}
	name := r.nextSpare[role]
	if name == "" {
		name = spareName(r.opts.Change, role, r.opts.Reviewers)
	}
	spare := &warmSpare{role: role, name: name, spec: spec, pin: pin, ready: make(chan struct{})}
	r.spares[role] = spare
	r.warmWG.Add(1)
	r.warmMu.Unlock()

	go func() {
		defer r.warmWG.Done()
		ctx, cancel := context.WithTimeout(r.warmCtx, r.startLimit)
		defer cancel()
		info, err := warmer.startWarm(ctx, spare.name, spare.role, command, inner.Name())
		r.warmMu.Lock()
		spare.info = info
		spare.err = err
		r.warmMu.Unlock()
		close(spare.ready)
	}()
}

// Close stops every spare and waits for the stops. The caller passes a fresh
// context because the run's own may already be canceled.
func (r *Runner) Close(ctx context.Context) error {
	r.warmMu.Lock()
	if r.warmClosed {
		r.warmMu.Unlock()
		return nil
	}
	r.warmClosed = true
	r.warmCancel()
	spares := make([]*warmSpare, 0, len(r.spares))
	for _, spare := range r.spares {
		spares = append(spares, spare)
	}
	r.warmMu.Unlock()

	done := make(chan struct{})
	go func() {
		r.warmWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}

	r.warmMu.Lock()
	live := spares[:0]
	for _, spare := range spares {
		// A spare whose start failed may have no terminal, and an adopted one
		// is the role's live agent now.
		if spare.adopted || spare.err != nil {
			continue
		}
		live = append(live, spare)
	}
	r.spares = map[string]*warmSpare{}
	r.warmMu.Unlock()

	var errs []error
	for _, spare := range live {
		if err := r.host.stop(ctx, spare.name); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Retire stops any live or warm agent for role under both its base and
// alternate names, then releases its slot in the grid.
func (r *Runner) Retire(ctx context.Context, role string) error {
	if role == "" {
		return nil
	}
	r.warmMu.Lock()
	names, ok := r.hosted[role]
	delete(r.hosted, role)
	delete(r.nextSpare, role)
	spare := r.spares[role]
	if spare != nil {
		delete(r.spares, role)
	}
	r.warmMu.Unlock()

	if !ok {
		names = [2]string{
			agentName(r.opts.Change, role, r.opts.Reviewers),
			spareName(r.opts.Change, role, r.opts.Reviewers),
		}
	}

	var errs []error
	stoppedSpare := ""
	if spare != nil {
		select {
		case <-spare.ready:
			if err := r.discardSpare(ctx, spare); err != nil {
				errs = append(errs, err)
			}
			stoppedSpare = spare.name
		case <-ctx.Done():
			errs = append(errs, ctx.Err())
		}
	}

	for i, name := range names {
		if name == "" || name == stoppedSpare || (i > 0 && name == names[0]) {
			continue
		}
		if err := r.awaitStop(ctx, name); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := r.host.stop(ctx, name); err != nil {
			errs = append(errs, err)
		}
	}

	r.opts.Grid.Release(role)
	return errors.Join(errs...)
}

// initializeSpare gives a role its alternate name. The first spare takes it
// until a turn adopts one.
func (r *Runner) initializeSpare(role, name string) {
	r.warmMu.Lock()
	defer r.warmMu.Unlock()
	if r.nextSpare[role] == "" {
		r.nextSpare[role] = name
	}
}

// preferSpare names the agent the next spare for the role should take.
func (r *Runner) preferSpare(role, name string) {
	r.warmMu.Lock()
	defer r.warmMu.Unlock()
	if !r.warmClosed {
		r.nextSpare[role] = name
	}
}

// pendingSpare returns a role's spare, or nil.
func (r *Runner) pendingSpare(role string) *warmSpare {
	r.warmMu.Lock()
	defer r.warmMu.Unlock()
	return r.spares[role]
}

// claimSpare marks a spare as the role's live agent and points the next spare
// at the name it left free.
func (r *Runner) claimSpare(spare *warmSpare) {
	r.warmMu.Lock()
	defer r.warmMu.Unlock()
	spare.adopted = true
	if r.spares[spare.role] == spare {
		delete(r.spares, spare.role)
	}
	next := spareName(r.opts.Change, spare.role, r.opts.Reviewers)
	if spare.name == next {
		next = agentName(r.opts.Change, spare.role, r.opts.Reviewers)
	}
	r.nextSpare[spare.role] = next
}

// discardSpare drops a spare that cannot serve the turn. A spare that never
// started has no terminal to stop; the next run's sweep covers a half start.
func (r *Runner) discardSpare(ctx context.Context, spare *warmSpare) error {
	r.warmMu.Lock()
	if r.spares[spare.role] == spare {
		delete(r.spares, spare.role)
	}
	started := spare.err == nil && !spare.adopted
	spare.adopted = true
	r.warmMu.Unlock()
	if !started {
		return nil
	}
	return r.host.stop(ctx, spare.name)
}

// stopLater stops an agent in the background, bounded and warned, so a spare
// can take the turn at once.
func (r *Runner) stopLater(name string) {
	r.warmMu.Lock()
	if _, ok := r.stopping[name]; ok {
		r.warmMu.Unlock()
		return
	}
	done := make(chan struct{})
	r.stopping[name] = done
	r.warmWG.Add(1)
	r.warmMu.Unlock()

	go func() {
		defer r.warmWG.Done()
		ctx, cancel := context.WithTimeout(context.Background(), warmStopTimeout)
		defer cancel()
		if err := r.host.stop(ctx, name); err != nil {
			r.warnAlways("stop %s after adopting a spare: %v", name, err)
		}
		r.warmMu.Lock()
		delete(r.stopping, name)
		close(done)
		r.warmMu.Unlock()
	}()
}

// awaitStop waits for a name's background stop, so a fresh agent cannot
// collide with the one it replaces.
func (r *Runner) awaitStop(ctx context.Context, name string) error {
	r.warmMu.Lock()
	done := r.stopping[name]
	r.warmMu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// takeSpare returns the role's spare once it is ready and matches this turn.
// A mismatch discards the spare and leaves the turn to start fresh.
func (a *roleAdapter) takeSpare(
	ctx context.Context,
	req harness.Request,
) (*warmSpare, bool, error) {
	spare := a.runner.pendingSpare(a.role)
	if spare == nil {
		return nil, false, nil
	}
	select {
	case <-spare.ready:
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
	if spare.err != nil {
		_ = a.runner.discardSpare(ctx, spare)
		return nil, false, nil //nolint:nilerr // a failed spare falls back to a fresh start
	}
	want, _, err := specFor(a.inner, a.starter, req, spare.pin)
	if err != nil {
		_ = a.runner.discardSpare(ctx, spare)
		return nil, false, nil //nolint:nilerr // the fresh start reports the same error
	}
	if !want.equal(spare.spec) {
		if err := a.runner.discardSpare(ctx, spare); err != nil {
			a.runner.warnAlways("discard %s spare %s: %v", a.role, spare.name, err)
		}
		return nil, false, nil
	}
	a.runner.claimSpare(spare)
	return spare, true, nil
}

// adopt makes a claimed spare the role's live agent.
func (a *roleAdapter) adopt(ctx context.Context, spare *warmSpare, req harness.Request) {
	a.name = spare.name
	a.session = newSessionToken(spare.name)
	a.pin = spare.pin
	a.model = req.Model
	a.system = req.System
	a.effort = req.Effort
	a.ledgerID = ""
	a.counted = nil
	if warmer, ok := a.runner.host.(warmHost); ok {
		if err := warmer.labelWarm(ctx, spare.name, false); err != nil {
			a.runner.warnAlways("clear the warm label on %s: %v", spare.name, err)
		}
	}
}
