package orchestrate

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
)

// workerTurn runs one worker attempt for a task and undoes forbidden edits.
func (r *runner) workerTurn(
	ctx context.Context,
	proposalBody string,
	designBody string,
	phase change.Phase,
	task change.Task,
	global int,
) error {
	// A resumed worker conversation already holds these documents. Send them
	// only when this turn starts the conversation.
	proposal, design, handoff := proposalBody, designBody, r.latestHandoff()
	if r.run.Sessions["worker"] != "" {
		proposal, design, handoff = "", "", ""
	}
	prompt := renderWorker(workerPrompt{
		Slug:       r.opts.Slug,
		Phase:      phase,
		Task:       task,
		TaskIndex:  r.run.Task,
		Global:     global,
		Proposal:   proposal,
		Design:     design,
		Handoff:    handoff,
		Feedback:   r.feedback(),
		Verify:     r.opts.Config.Implement.Verify,
		DesignPath: filepath.Join(r.changes.Dir(r.opts.Slug), change.DesignFile),
	})
	name := fmt.Sprintf("worker-p%d-t%d-r%d.log", phase.Number, global, r.run.Round)
	r.observe(EventWorkerStarted, func(event *Event) {
		event.Agent = 0
		event.AgentRole = r.roles.Worker
		event.State = AgentWorking
		event.Detail = fmt.Sprintf("round %d", r.run.Round)
	})
	if err := r.runWorker(ctx, prompt, name); err != nil {
		return err
	}
	r.observe(EventWorkerDone, func(event *Event) {
		event.Agent = 0
		event.AgentRole = r.roles.Worker
		event.State = AgentPassed
	})
	return r.afterTurn(designBody)
}

// runWorker runs the worker adapter and keeps its session for the phase.
func (r *runner) runWorker(ctx context.Context, prompt, logName string) error {
	role := r.roles.Worker
	req := harness.Request{
		Dir:           r.worktree.Dir,
		Prompt:        prompt,
		Mode:          harness.Batch,
		Model:         modelFor(r.opts.Config, role),
		Session:       r.run.Sessions["worker"],
		Permissions:   r.workerPermissions(),
		Role:          "worker",
		ResumePending: r.resumePending("worker"),
	}
	r.observeSession(0, role, r.run.Sessions["worker"])
	result, err := r.callHarness(ctx, turn{
		adapter: r.worker,
		req:     req,
		role:    "worker",
		spec:    role,
		agent:   0,
		logName: logName,
		stream:  true,
	})
	if err != nil {
		return r.stop(err.Error())
	}
	if result.Blocked {
		return r.stopBlocked("worker", result.Agent, result.Prompted)
	}
	if err := r.clearPending("worker"); err != nil {
		return err
	}
	if result.Session != "" {
		r.run.Sessions["worker"] = result.Session
		r.observeSession(0, role, result.Session)
	}
	return nil
}

// workerPermissions is Edit unless the project opted into yolo.
func (r *runner) workerPermissions() harness.Permissions {
	if r.opts.Config.Implement.Permissions == "yolo" {
		return harness.Yolo
	}
	return harness.Edit
}

// afterTurn resets anything the worker did that only the binary may do.
func (r *runner) afterTurn(designBefore string) error {
	if err := r.revertAgentTicks(designBefore, filepath.Join(
		r.changes.Dir(r.opts.Slug), change.DesignFile,
	)); err != nil {
		return err
	}
	return r.restoreBranch()
}

// revertAgentTicks un-ticks boxes the worker ticked.
func (r *runner) revertAgentTicks(designBefore, designPath string) error {
	after, err := os.ReadFile(designPath) //nolint:gosec // worktree file
	if err != nil {
		return r.stop(fmt.Sprintf("read design after the turn: %v", err))
	}
	body, reverted, err := change.RevertTicks(designBefore, string(after))
	if err != nil {
		return r.stop(fmt.Sprintf("design TODO no longer parses: %v", err))
	}
	if len(reverted) == 0 {
		return nil
	}
	if err := fsx.WriteFile(designPath, []byte(body)); err != nil {
		return err
	}
	r.report("warning: reset %d checkbox(es) the worker ticked: %s",
		len(reverted), strings.Join(reverted, ", "))
	return nil
}

// restoreBranch rewinds a branch the worker moved. The working tree keeps its
// changes, so no work is lost.
func (r *runner) restoreBranch() error {
	expected := r.run.BranchHead
	if expected == "" {
		expected = r.run.Base
	}
	head, err := r.worktree.Head()
	if err != nil {
		return err
	}
	if head == expected {
		return nil
	}
	if err := r.worktree.ResetMixed(expected); err != nil {
		return r.stop(fmt.Sprintf("reset branch after the worker moved it: %v", err))
	}
	r.report("warning: the worker moved branch %s; reset to %s and kept the working tree",
		r.run.Branch, shortCommit(expected))
	return nil
}

// feedback reads the current feedback file, if any.
func (r *runner) feedback() string {
	content, err := os.ReadFile(filepath.Join(r.runs.Dir(r.run.ID), "feedback.md"))
	if err != nil {
		return ""
	}
	return string(content)
}

// verifyLogName names a verify log by phase, task, and round. A phase fix
// round has no task, so it uses "review" in the task slot. No step overwrites
// another step's log.
func verifyLogName(phase, task, round int, scope string) string {
	if scope == reviewScopePhase {
		return fmt.Sprintf("verify-p%d-review-r%d.log", phase, round)
	}
	return fmt.Sprintf("verify-p%d-t%d-r%d.log", phase, task, round)
}

// runVerify runs the project's verify commands in the worktree. The task is
// the global task number, or zero for a phase review fix round.
func (r *runner) runVerify(ctx context.Context, task int, scope string) VerifyResult {
	verification := verify(ctx, r.worktree.Dir, r.opts.Config.Implement.Verify)
	if verification.Passed {
		r.run.Verify = "passed"
	} else {
		r.run.Verify = "failed: " + verification.Failed
	}
	if err := fsx.WriteFile(
		filepath.Join(
			r.runs.Dir(r.run.ID),
			verifyLogName(r.run.Phase, task, r.run.Round, scope),
		),
		[]byte(verification.Output),
	); err != nil {
		r.report("warning: write verify log: %v", err)
	}
	return verification
}

// Review scopes tell a reviewer prompt what it covers.
const (
	reviewScopeTask  = "task"
	reviewScopePhase = "phase"
)

// review runs every reviewer against the diff since base and returns their
// verdicts. The scope is the prompt kind, "task" or "phase".
func (r *runner) review(
	ctx context.Context,
	task change.Task,
	global int,
	verification VerifyResult,
	base string,
	scope string,
) ([]Verdict, error) {
	diff, err := r.worktree.DiffSince(base)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(diff) == "" {
		r.report("no changes since the last checkpoint; skipping reviewers")
		return nil, nil
	}
	if verification.Passed && r.shouldSkipReview(diff) {
		r.report("review skipped: tests and docs only")
		r.observe(EventReviewSkipped, func(event *Event) {
			event.Detail = "tests and docs only"
		})
		return nil, nil
	}
	preTree, err := r.worktree.Tree()
	if err != nil {
		return nil, err
	}
	design, _, err := r.readDesign()
	if err != nil {
		return nil, err
	}
	proposalBody := r.readProposal()
	designBody := design.Body

	turns := make([]reviewerTurn, 0, len(r.reviewers))
	stem := fmt.Sprintf("review-t%d-r%d", global, r.run.Round)
	logStem := fmt.Sprintf("review-p%d-t%d-r%d", r.run.Phase, global, r.run.Round)
	if scope == reviewScopePhase {
		stem = fmt.Sprintf("review-p%d-r%d", r.run.Phase, r.run.Round)
		logStem = stem
	}
	for i, adapter := range r.reviewers {
		role := r.roles.Reviewers[i]
		name := fmt.Sprintf("%s-%d.md", stem, i+1)
		path := filepath.Join(r.worktree.Dir, ".good-vibes", "runs", r.run.ID, name)
		_ = os.Remove(path)
		sessionKey := r.reviewerSessionKey(i)
		// A resumed reviewer conversation already holds the proposal, design,
		// and review context. Send them only when this turn starts it.
		proposal, designText, reviewContext := "", "", ""
		if r.run.Sessions[sessionKey] == "" {
			proposal, designText, reviewContext = proposalBody, designBody, r.prompts.context
		}
		prompt, err := renderPrompt(r.prompts.reviewer, reviewerPrompt{
			Slug:        r.opts.Slug,
			Reviewer:    role.String(),
			Number:      i + 1,
			Task:        task.Text,
			Diff:        diff,
			Verify:      verification.Output,
			Scope:       scope,
			Proposal:    proposal,
			Design:      designText,
			DesignPath:  design.Path,
			VerdictPath: path,
			Context:     reviewContext,
		})
		if err != nil {
			return nil, r.stop(err.Error())
		}
		turns = append(turns, reviewerTurn{
			adapter:     adapter,
			reviewer:    role.String(),
			role:        role,
			roleKey:     fmt.Sprintf("reviewer-%d", i+1),
			path:        path,
			archivePath: filepath.Join(r.runs.Dir(r.run.ID), name),
			sessionKey:  sessionKey,
			logName:     fmt.Sprintf("%s-%d.log", logStem, i+1),
			prompt:      prompt,
			model:       modelFor(r.opts.Config, role),
		})
	}
	verdicts, err := r.runReviewers(ctx, turns)
	if err != nil {
		return nil, r.stop(err.Error())
	}
	if err := r.checkReviewTree(preTree); err != nil {
		return nil, err
	}
	return verdicts, nil
}

// shouldSkipReview reports whether a passing diff holds only tests and docs, so
// a reviewer turn would add nothing. The caller must have a passing verify.
func (r *runner) shouldSkipReview(diff string) bool {
	paths := diffPaths(diff)
	if len(paths) == 0 {
		return false
	}
	docsRoot := filepath.ToSlash(filepath.Clean(r.opts.Config.Docs.Root))
	// The change folder holds the proposal, design, and handoffs. Approving a
	// task ticks its box there, so those edits must not force a review of a
	// phase whose code changes are only tests or docs.
	changeRoot := filepath.ToSlash(filepath.Join(r.opts.Config.Change.Dir, r.opts.Slug))
	for _, path := range paths {
		if isTestPath(path) || withinDir(path, docsRoot) || withinDir(path, changeRoot) {
			continue
		}
		return false
	}
	return true
}

// isTestPath reports whether a changed path is a test file.
func isTestPath(path string) bool {
	return strings.HasSuffix(path, "_test.go") ||
		path == "test" ||
		strings.HasPrefix(path, "test/")
}

// withinDir reports whether a path is a folder or lives under it.
func withinDir(path, dir string) bool {
	if dir == "" || dir == "." {
		return false
	}
	return path == dir || strings.HasPrefix(path, dir+"/")
}

// diffPaths returns the project paths a unified diff touches. It reads the
// --- and +++ headers plus rename lines, so added, deleted, and renamed files
// all count. A header-only window keeps added lines that start with +++ from
// looking like a path.
func diffPaths(diff string) []string {
	var paths []string
	seen := make(map[string]bool)
	header := false
	add := func(path string) {
		path = trimDiffPrefix(strings.Trim(path, `"`))
		if path == "" || path == "/dev/null" || seen[path] {
			return
		}
		seen[path] = true
		paths = append(paths, path)
	}
	for line := range strings.SplitSeq(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			header = true
		case strings.HasPrefix(line, "@@"):
			header = false
		case strings.HasPrefix(line, "rename from "):
			add(strings.TrimPrefix(line, "rename from "))
		case strings.HasPrefix(line, "rename to "):
			add(strings.TrimPrefix(line, "rename to "))
		case header && strings.HasPrefix(line, "+++ "):
			add(strings.TrimPrefix(line, "+++ "))
		case header && strings.HasPrefix(line, "--- "):
			add(strings.TrimPrefix(line, "--- "))
		}
	}
	return paths
}

// trimDiffPrefix strips git's single-letter path prefix, which is a/, b/, or a
// mnemonic pair such as c/ and i/ under a custom diff.mnemonicPrefix.
func trimDiffPrefix(path string) string {
	if len(path) > 2 && path[1] == '/' {
		return path[2:]
	}
	return path
}

// reviewHandoff asks reviewers to check the phase handoff.
func (r *runner) reviewHandoff(
	ctx context.Context,
	phase change.Phase,
	handoff string,
) ([]Verdict, error) {
	if len(r.reviewers) == 0 {
		return nil, nil
	}
	preTree, err := r.worktree.Tree()
	if err != nil {
		return nil, err
	}
	design, _, err := r.readDesign()
	if err != nil {
		return nil, err
	}
	proposalBody := r.readProposal()
	designBody := design.Body

	turns := make([]reviewerTurn, 0, len(r.reviewers))
	for i, adapter := range r.reviewers {
		role := r.roles.Reviewers[i]
		name := fmt.Sprintf("handoff-p%d-%d.md", phase.Number, i+1)
		path := filepath.Join(r.worktree.Dir, ".good-vibes", "runs", r.run.ID, name)
		_ = os.Remove(path)
		sessionKey := r.reviewerSessionKey(i)
		// A resumed reviewer conversation already holds the proposal, design,
		// and review context. Send them only when this turn starts it.
		proposal, designText, reviewContext := "", "", ""
		if r.run.Sessions[sessionKey] == "" {
			proposal, designText, reviewContext = proposalBody, designBody, r.prompts.context
		}
		prompt, err := renderPrompt(r.prompts.handoff, handoffReviewPrompt{
			Slug:        r.opts.Slug,
			Reviewer:    role.String(),
			Number:      i + 1,
			Phase:       phase,
			Proposal:    proposal,
			Design:      designText,
			DesignPath:  design.Path,
			Handoff:     handoff,
			VerdictPath: path,
			Context:     reviewContext,
		})
		if err != nil {
			return nil, r.stop(err.Error())
		}
		turns = append(turns, reviewerTurn{
			adapter:     adapter,
			reviewer:    role.String(),
			role:        role,
			roleKey:     fmt.Sprintf("reviewer-%d", i+1),
			path:        path,
			archivePath: filepath.Join(r.runs.Dir(r.run.ID), name),
			sessionKey:  sessionKey,
			logName:     fmt.Sprintf("handoff-review-p%d-%d.log", phase.Number, i+1),
			prompt:      prompt,
			model:       modelFor(r.opts.Config, role),
		})
	}
	verdicts, err := r.runReviewers(ctx, turns)
	if err != nil {
		return nil, r.stop(err.Error())
	}
	if err := r.checkReviewTree(preTree); err != nil {
		return nil, err
	}
	return verdicts, nil
}

// reviewerTurn is one reviewer request.
type reviewerTurn struct {
	adapter     harness.Adapter
	reviewer    string
	role        Role
	roleKey     string
	path        string
	archivePath string
	sessionKey  string
	logName     string
	prompt      string
	model       string
}

// reviewerOutcome is one reviewer's result.
type reviewerOutcome struct {
	verdict  Verdict
	session  string
	blocked  bool
	prompted bool
	agent    string
	err      error
}

// runReviewers runs reviewers in parallel and collects their verdicts. Their
// streams go to transcripts only, so a shared terminal writer is not raced.
func (r *runner) runReviewers(ctx context.Context, turns []reviewerTurn) ([]Verdict, error) {
	outcomes := make([]reviewerOutcome, len(turns))
	for i, turn := range turns {
		index := i
		reviewer := turn
		r.observe(EventReviewStarted, func(event *Event) {
			event.Agent = index + 1
			event.AgentRole = reviewer.role
			event.State = AgentWorking
			event.Detail = reviewer.reviewer
		})
		r.observeSession(index+1, reviewer.role, r.run.Sessions[reviewer.sessionKey])
	}
	var wg sync.WaitGroup
	for i := range turns {
		wg.Go(func() {
			reviewer := turns[i]
			req := harness.Request{
				Dir:           r.worktree.Dir,
				Prompt:        reviewer.prompt,
				Mode:          harness.Batch,
				Model:         reviewer.model,
				Session:       r.run.Sessions[reviewer.sessionKey],
				Permissions:   harness.Edit,
				Role:          reviewer.roleKey,
				ResumePending: r.resumePending(reviewer.roleKey),
			}
			result, err := r.callHarness(ctx, turn{
				adapter: reviewer.adapter,
				req:     req,
				role:    reviewer.roleKey,
				spec:    reviewer.role,
				agent:   i + 1,
				logName: reviewer.logName,
			})
			if err != nil {
				outcomes[i] = reviewerOutcome{err: err}
				return
			}
			if result.Blocked {
				outcomes[i] = reviewerOutcome{blocked: true, prompted: result.Prompted, agent: result.Agent}
				return
			}
			archiveVerdict(reviewer.path, reviewer.archivePath)
			verdict := requireVerdict(reviewer.path, reviewer.reviewer)
			outcomes[i] = reviewerOutcome{verdict: verdict, session: result.Session}
		})
	}
	wg.Wait()

	verdicts := make([]Verdict, 0, len(turns))
	blockedRole, blockedAgent, blockedPrompted := "", "", false
	for i, outcome := range outcomes {
		if outcome.err != nil {
			r.observe(EventReviewDone, func(event *Event) {
				event.Agent = i + 1
				event.AgentRole = turns[i].role
				event.State = AgentFailed
				event.Detail = outcome.err.Error()
			})
			return nil, fmt.Errorf("reviewer %d: %w", i+1, outcome.err)
		}
		if outcome.blocked {
			r.observe(EventReviewDone, func(event *Event) {
				event.Agent = i + 1
				event.AgentRole = turns[i].role
				event.State = AgentBlocked
			})
			if blockedRole == "" {
				blockedRole, blockedAgent, blockedPrompted = turns[i].roleKey, outcome.agent, outcome.prompted
			}
			continue
		}
		state := AgentPassed
		if !outcome.verdict.Approved {
			state = AgentFailed
		}
		verdict := outcome.verdict
		role := turns[i].role
		r.observe(EventReviewDone, func(event *Event) {
			event.Agent = i + 1
			event.AgentRole = role
			event.State = state
			event.Blockers = len(verdict.Blockers)
			event.Nits = len(verdict.Nits)
		})
		if outcome.session != "" {
			r.run.Sessions[turns[i].sessionKey] = outcome.session
			r.observeSession(i+1, role, outcome.session)
		}
		if err := r.clearPending(turns[i].roleKey); err != nil {
			return nil, err
		}
		verdicts = append(verdicts, outcome.verdict)
	}
	if blockedRole != "" {
		return nil, r.stopBlocked(blockedRole, blockedAgent, blockedPrompted)
	}
	return verdicts, nil
}

// reviewerSessionKey keeps a reviewer session for a phase or a task. Phase
// review cadence has one review per phase, so it always keeps one conversation
// per phase.
func (r *runner) reviewerSessionKey(index int) string {
	if r.opts.Config.Implement.ReviewCadence == reviewScopePhase {
		return fmt.Sprintf("reviewer-%d-p%d", index+1, r.run.Phase)
	}
	if r.opts.Config.Implement.ReviewerSession == "task" {
		return fmt.Sprintf("reviewer-%d-t%d", index+1, r.run.Task)
	}
	return fmt.Sprintf("reviewer-%d-p%d", index+1, r.run.Phase)
}

// clearTaskReviewerSessions drops task-scoped reviewer conversations once the
// task is approved, so state.json holds only active sessions.
func (r *runner) clearTaskReviewerSessions() {
	if r.opts.Config.Implement.ReviewCadence == reviewScopePhase {
		return
	}
	if r.opts.Config.Implement.ReviewerSession != "task" {
		return
	}
	suffix := fmt.Sprintf("-t%d", r.run.Task)
	for key := range r.run.Sessions {
		if strings.HasPrefix(key, "reviewer-") && strings.HasSuffix(key, suffix) {
			delete(r.run.Sessions, key)
		}
	}
}

// checkReviewTree enforces the reviewer's read-only rule. A reviewer that
// changed the worktree is undone and the run stops.
func (r *runner) checkReviewTree(preTree string) error {
	postTree, err := r.worktree.Tree()
	if err != nil {
		return err
	}
	if postTree == preTree {
		return nil
	}
	if err := r.worktree.ResetToTree(preTree); err != nil {
		return r.stop(fmt.Sprintf("a reviewer changed the worktree and the reset failed: %v", err))
	}
	return r.stop("a reviewer changed the worktree; its changes were reset")
}

// turn is one harness turn plus the display metadata around it.
type turn struct {
	adapter harness.Adapter
	req     harness.Request
	// role names the turn in logs and errors, for example reviewer-1.
	role string
	// spec is the role's harness and model, for a display.
	spec Role
	// agent is 0 for the worker and 1..N for reviewers.
	agent int
	// logName is the transcript file inside the run folder.
	logName string
	// stream copies the worker's output to the terminal when no observer is
	// present. Reviewer streams go to transcripts only.
	stream bool
}

// callHarness runs one adapter turn with a timeout and a transcript.
func (r *runner) callHarness(ctx context.Context, t turn) (harness.Result, error) {
	logFile, err := r.openLog(t.logName)
	if err != nil {
		return harness.Result{}, err
	}
	defer func() { _ = logFile.Close() }()

	req := t.req
	switch {
	case r.opts.Observer != nil:
		live := &logWriter{
			runner:  r,
			role:    t.role,
			agent:   t.agent,
			spec:    t.spec,
			narrate: narratorFor(t.adapter, req.Dir),
		}
		req.Stdout = io.MultiWriter(logFile, live)
		req.Stderr = req.Stdout
		defer live.Flush()
	case t.stream:
		req.Stdout = io.MultiWriter(logFile, r.opts.Stdout)
		req.Stderr = io.MultiWriter(logFile, r.opts.Stderr)
	default:
		req.Stdout = logFile
		req.Stderr = logFile
	}

	callCtx := ctx
	if r.callTimeout > 0 {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(ctx, r.callTimeout)
		defer cancel()
	}
	result, runErr := t.adapter.Run(callCtx, req)
	if runErr != nil {
		if callCtx.Err() != nil && ctx.Err() == nil {
			return result, fmt.Errorf(
				"%s timed out after %s; %s",
				t.role,
				r.callTimeout,
				r.transcriptHint(t.logName),
			)
		}
		return result, fmt.Errorf("%s: %w; %s", t.role, runErr, r.transcriptHint(t.logName))
	}
	if result.ExitCode != 0 {
		return result, fmt.Errorf(
			"%s exited with code %d; %s",
			t.role,
			result.ExitCode,
			r.transcriptHint(t.logName),
		)
	}
	return result, nil
}

// narratorFor asks an adapter for a per-turn stream decoder.
func narratorFor(adapter harness.Adapter, dir string) harness.LineNarrator {
	narrator, ok := adapter.(harness.Narrator)
	if !ok {
		return nil
	}
	return narrator.Narrator(dir)
}

// observeSession tells a display which harness conversation an agent uses.
func (r *runner) observeSession(agent int, role Role, session string) {
	if session == "" {
		return
	}
	r.observe(EventSession, func(event *Event) {
		event.Agent = agent
		event.AgentRole = role
		event.Session = session
		event.Dir = r.worktree.Dir
	})
}

// transcriptHint points a person at the turn's transcript and repeats the last
// output line. It runs only on a failed turn, so the read cost is paid once.
func (r *runner) transcriptHint(logName string) string {
	path := filepath.Join(r.runs.Dir(r.run.ID), logName)
	shown := path
	if rel, err := filepath.Rel(r.opts.ProjectDir, path); err == nil && !strings.HasPrefix(rel, "..") {
		shown = rel
	}
	content, err := os.ReadFile(path) //nolint:gosec // path is inside the run folder
	if err != nil {
		return "transcript: " + shown
	}
	var tail []string
	for line := range strings.SplitSeq(strings.TrimRight(string(content), "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		tail = append(tail, line)
		if len(tail) > 2 {
			tail = tail[1:]
		}
	}
	if len(tail) == 0 {
		return "transcript: " + shown
	}
	return fmt.Sprintf("%s (transcript: %s)", truncateRunes(strings.Join(tail, " · "), 240), shown)
}

// logWriter turns a harness stream into activity events for the live display.
// The full stream still goes to the transcript file.
type logWriter struct {
	runner  *runner
	role    string
	agent   int
	spec    Role
	narrate harness.LineNarrator
	session string
	buf     []byte
}

// Write buffers a chunk and emits each complete line.
func (w *logWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		index := bytes.IndexByte(w.buf, '\n')
		if index < 0 {
			break
		}
		line := strings.TrimRight(string(w.buf[:index]), "\r")
		w.buf = w.buf[index+1:]
		w.emit(line)
	}
	return len(p), nil
}

// Flush emits a final line without a newline.
func (w *logWriter) Flush() {
	if len(w.buf) > 0 {
		w.emit(string(w.buf))
		w.buf = nil
	}
}

// emit sends one non-empty line to the observer as a compact note.
func (w *logWriter) emit(line string) {
	line = strings.TrimRight(line, "\r")
	if strings.TrimSpace(line) == "" {
		return
	}
	if session := harness.SessionID([]byte(line)); session != "" && session != w.session {
		w.session = session
		w.runner.observeSession(w.agent, w.spec, session)
	}

	notes := []harness.Note{{Kind: harness.NotePlain, Text: truncateRunes(line, 240)}}
	if w.narrate != nil {
		if parsed, ok := w.narrate([]byte(line)); ok {
			notes = parsed
		}
	}
	for _, note := range notes {
		if note.Usage != nil {
			usage := *note.Usage
			w.runner.addTaskUsage(usage)
			w.runner.observe(EventUsage, func(event *Event) {
				event.Detail = w.role
				event.Agent = w.agent
				event.AgentRole = w.spec
				event.Usage = usage
			})
		}
		if note.Text == "" {
			continue
		}
		w.runner.observe(EventLog, func(event *Event) {
			event.Detail = w.role
			event.Agent = w.agent
			event.AgentRole = w.spec
			event.Note = note.Kind
			event.Log = note.Text
		})
	}
}

// truncateRunes cuts text to a rune limit.
func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// archiveVerdict copies a reviewer's file into the run folder, where it
// survives the worktree. Reviewers write inside the worktree because a harness
// sandbox will not let them write outside it.
func archiveVerdict(source, target string) {
	content, err := os.ReadFile(source) //nolint:gosec // run folder path
	if err != nil {
		return
	}
	_ = fsx.WriteFile(target, content)
}

// openLog creates one run transcript.
func (r *runner) openLog(name string) (*os.File, error) {
	path := filepath.Join(r.runs.Dir(r.run.ID), name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // run folder
	if err != nil {
		return nil, fmt.Errorf("open transcript %s: %w", path, err)
	}
	return file, nil
}
