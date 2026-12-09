package orchestrate

import (
	"errors"
	"fmt"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
)

// checkpointKind names why a checkpoint is written: task, phase-fix, handoff,
// landing, integration, sync, final, close, summary, or resync-verify. The kind
// decides the record's name, ref, message, usage source, forecast refresh, and
// whether it commits at once.
type checkpointKind string

const (
	kindTask         checkpointKind = "task"
	kindPhaseFix     checkpointKind = "phase-fix"
	kindHandoff      checkpointKind = "handoff"
	kindLanding      checkpointKind = "landing"
	kindIntegration  checkpointKind = "integration"
	kindSync         checkpointKind = "sync"
	kindFinal        checkpointKind = "final"
	kindClose        checkpointKind = "close"
	kindSummary      checkpointKind = "summary"
	kindResyncVerify checkpointKind = "resync-verify"
)

// usageSource says where a checkpoint's usage comes from. A lane task owns an
// open window, a runner round sums the turns it already measured, and a
// replace or close records its spend elsewhere.
type usageSource int

const (
	usageWindow usageSource = iota
	usageGiven
	usageNone
)

// kindRule holds every difference between checkpoint kinds. The module reads
// the rule, so no caller chooses a step, usage source, forecast, or commit.
type kindRule struct {
	// replace re-snapshots the last checkpoint instead of appending. A fold
	// keeps the history it already has and only moves the tree forward.
	replace bool
	// usage names where the saved spend comes from. Choosing the wrong source
	// double counts a round in the rollup.
	usage usageSource
	// forecast refreshes the conflict forecast after the write. A re-snapshot
	// makes a new newest tree, so a kind that skips it saves a stale answer.
	forecast bool
	// commit materializes the checkpoint now. A kind that leaves it to a later
	// phase, such as landing or sync, is false.
	commit bool
	// rollback drops the appended record when commit fails. Only close needs
	// it: Plan.Apply resets the worktree, so the record would point nowhere.
	rollback bool
	// final marks the final gate's checkpoint.
	final bool
	// close marks the auto-close checkpoint.
	close bool
}

// kindRules lists the kinds and their differences.
var kindRules = map[checkpointKind]kindRule{
	// A task approval closes the lane's usage window, refreshes the forecast
	// against the new newest tree, and commits at once. It is the one kind a
	// person expects to see on the branch as soon as the design box ticks.
	kindTask: {
		usage:    usageWindow,
		forecast: true,
		commit:   true,
	},
	// A phase review fix is a lane append like a task: the same window, the
	// same forecast, and the same immediate commit.
	kindPhaseFix: {
		usage:    usageWindow,
		forecast: true,
		commit:   true,
	},
	// A handoff re-snapshots the phase's last checkpoint, so the handoff tree
	// reaches the branch on replay. It keeps that record's name, message, and
	// usage. The new tree is the newest one, so the forecast must be recomputed.
	kindHandoff: {
		replace:  true,
		usage:    usageNone,
		forecast: true,
		commit:   true,
	},
	// A landing folds one parallel lane into the run worktree and appends its
	// own phase ref. group.go materializes every landing at once after the
	// combined verify, so the module leaves the commit to that phase.
	kindLanding: {
		usage:    usageGiven,
		forecast: true,
	},
	// An integration resolves one group's merge or verify problem and appends
	// integrate-<group>. Like a landing, it leaves the commit to group end.
	kindIntegration: {
		usage:    usageGiven,
		forecast: true,
	},
	// A base sync records the replayed tree as `sync` under a `sync-<target>`
	// ref. It runs before the base moves, so a forecast here would compare
	// against the old base; finishSync clears the forecast after the move. The
	// replay commits, so the module must not.
	kindSync: {
		usage: usageGiven,
	},
	// Final gate fixes are the last tree before close, so they carry the final
	// marker and commit at once so the branch has them before close-out runs.
	kindFinal: {
		usage:    usageGiven,
		forecast: true,
		commit:   true,
		final:    true,
	},
	// The close appends the close-out tree and commits it at once, so the
	// branch holds the ADR before finish. Its spend lives in Closeout.Usage,
	// and it rolls its record back when the commit fails because Plan.Apply
	// resets the worktree to a tree the record would no longer describe.
	kindClose: {
		usage:    usageNone,
		forecast: true,
		commit:   true,
		rollback: true,
		close:    true,
	},
	// The summary re-snapshots the last checkpoint so the summary reaches the
	// branch. A re-snapshot makes a new newest tree, so it refreshes the
	// forecast, and it keeps the record's name, message, and usage.
	kindSummary: {
		replace:  true,
		usage:    usageNone,
		forecast: true,
		commit:   true,
	},
	// A resync verify fold re-snapshots the last checkpoint when a verify fixer
	// writes files during a ship-time resync, so Materialize sees a checkpointed
	// worktree. It keeps the record's name, message, and usage.
	kindResyncVerify: {
		replace: true,
		usage:   usageNone,
		commit:  true,
	},
}

// checkpointWrite is what the caller knows. The module derives the rest.
type checkpointWrite struct {
	Kind    checkpointKind
	Phase   change.Phase // task, phase fix, handoff, landing, integration
	Todo    *change.Todo // landing and integration last task; sync, final, close phase
	Task    int          // task: the global task number
	Text    string       // task: the task text; close: the subject
	Subject string       // landing and close: commit text the caller already has
	Body    string
	Usage   Usage  // landing, integration, sync, final: the round's usage
	Group   string // integration
	Target  string // sync: the new base commit
}

// checkpoint writes one checkpoint and returns the record it saved. A replace
// kind with nothing to replace returns the zero Checkpoint and no error.
func (l *lane) checkpoint(w checkpointWrite) (Checkpoint, error) {
	rule, ok := kindRules[w.Kind]
	if !ok {
		return Checkpoint{}, fmt.Errorf("checkpoint: unknown kind %q", w.Kind)
	}
	name := l.checkpointName(w)
	message := l.checkpointMessage(w)
	subject, body := l.checkpointText(w)
	phase, task, err := l.checkpointPhase(w)
	if err != nil {
		return Checkpoint{}, err
	}

	checkpoints := l.cur().Checkpoints
	replacing := false
	var ref string
	if rule.replace {
		if len(checkpoints) == 0 {
			return Checkpoint{}, nil
		}
		last := &checkpoints[len(checkpoints)-1]
		if w.Phase.Number != 0 && last.Phase != w.Phase.Number {
			return Checkpoint{}, nil
		}
		// A fold reuses the last checkpoint's ref and message, so the history
		// keeps its name and only the tree moves.
		ref = last.Ref
		message = last.Message
		replacing = true
	} else {
		ref = l.checkpointRef(l.checkpointRefName(w, name))
	}

	snapshot, err := l.worktree.Snapshot(ref, message)
	if err != nil {
		return Checkpoint{}, fmt.Errorf("checkpoint %s: %w", name, err)
	}
	// Every kind clears the step the same way, under the run lock the recorder
	// already holds. A runner kind used to write the field directly.
	l.setStep("")

	prev := len(l.cur().Checkpoints)
	var record Checkpoint
	if replacing {
		last := &l.cur().Checkpoints[len(l.cur().Checkpoints)-1]
		last.Commit = snapshot.Commit
		last.Tree = snapshot.Tree
		record = *last
	} else {
		record = Checkpoint{
			Name:          name,
			Ref:           snapshot.Ref,
			Commit:        snapshot.Commit,
			Tree:          snapshot.Tree,
			Phase:         phase.Number,
			PhaseName:     phase.Name,
			Task:          task,
			Final:         rule.final,
			Close:         rule.close,
			Message:       message,
			CommitSubject: subject,
			CommitBody:    body,
			Usage:         l.checkpointUsage(rule.usage, w.Usage),
			At:            l.r.opts.Now().UTC().Format(time.RFC3339),
		}
		l.cur().Checkpoints = append(l.cur().Checkpoints, record)
	}
	if rule.forecast {
		l.r.refreshForecast(snapshot.Tree)
	}
	if rule.commit {
		if err := l.store.commit(); err != nil {
			if rule.rollback {
				l.cur().Checkpoints = l.cur().Checkpoints[:prev]
			}
			return Checkpoint{}, err
		}
	}
	return record, nil
}

// checkpointName is the record name each kind writes.
func (l *lane) checkpointName(w checkpointWrite) string {
	switch w.Kind {
	case kindTask:
		return taskCheckpointName(w.Task)
	case kindPhaseFix:
		return fmt.Sprintf("phase-%d-review-%d", w.Phase.Number, l.cur().Round)
	case kindHandoff:
		// The ref comes from the record being replaced, but the error a failed
		// snapshot returns should still name what it was writing.
		return fmt.Sprintf("phase-%d-handoff", w.Phase.Number)
	case kindLanding:
		return fmt.Sprintf("phase-%d", w.Phase.Number)
	case kindIntegration:
		return integrationCheckpointName(l.cur().Checkpoints, w.Group)
	case kindSync:
		return syncCheckpointName
	case kindFinal:
		return "final"
	case kindClose:
		return "close"
	case kindSummary:
		// A summary replaces the last checkpoint, so this name only labels a
		// failed snapshot.
		return "summary"
	case kindResyncVerify:
		// Resync verify replaces the last checkpoint, so this name only labels a
		// failed snapshot.
		return "resync-verify"
	default:
		return ""
	}
}

// checkpointRefName is the ref suffix a kind writes. A sync records its name as
// `sync` but adds the target to the ref, so a later sync never overwrites an
// earlier resolution.
func (l *lane) checkpointRefName(w checkpointWrite, name string) string {
	if w.Kind == kindSync {
		return fmt.Sprintf("%s-%s", syncCheckpointName, shortCommit(w.Target))
	}
	return name
}

// checkpointMessage is the commit message each kind writes.
func (l *lane) checkpointMessage(w checkpointWrite) string {
	switch w.Kind {
	case kindTask:
		return w.Text
	case kindPhaseFix:
		return fmt.Sprintf("Fix phase %d review findings: %s", w.Phase.Number, w.Phase.Name)
	case kindLanding:
		return fmt.Sprintf("Phase %d: %s", w.Phase.Number, displayPhaseName(w.Phase))
	case kindIntegration:
		return fmt.Sprintf("Integrate group %q", w.Group)
	case kindSync:
		return fmt.Sprintf("Sync with %s at %s", l.r.run.BaseBranch, shortCommit(w.Target))
	case kindFinal:
		return "Final gate fixes"
	case kindClose:
		return w.Text
	default:
		return ""
	}
}

// checkpointText is the commit subject and body each kind writes. A task,
// phase fix, integration, sync, or final reads its note; a landing or close
// hands the text in.
func (l *lane) checkpointText(w checkpointWrite) (subject, body string) {
	switch w.Kind {
	case kindTask:
		return change.ParseCommitNote(l.readNote(l.taskNotePath(w.Task)))
	case kindPhaseFix:
		return change.ParseCommitNote(l.readNote(l.phaseFixNotePath(w.Phase.Number)))
	case kindIntegration:
		return change.ParseCommitNote(l.readNote(l.integrateNotePath(w.Group)))
	case kindSync:
		return change.ParseCommitNote(l.readNote(l.integrateNotePath(syncNoteKey)))
	case kindFinal:
		return change.ParseCommitNote(l.readNote(l.finalFixNotePath()))
	default:
		return w.Subject, w.Body
	}
}

// checkpointPhase is the phase and global task a kind files under. Sync and
// final belong to the last phase that carries work. Landing and integration
// name their phase and file under its last task, so a rollup counts the task.
func (l *lane) checkpointPhase(w checkpointWrite) (change.Phase, int, error) {
	switch w.Kind {
	case kindSync:
		last, ok := lastPhaseWithTasks(w.Todo)
		if !ok {
			return change.Phase{}, 0,
				errors.New("base sync: the design has no phase to file the checkpoint under")
		}
		return last, 0, nil
	case kindFinal:
		last, ok := lastPhaseWithTasks(w.Todo)
		if !ok {
			return change.Phase{}, 0,
				errors.New("final gate: the design has no phase to file the checkpoint under")
		}
		return last, 0, nil
	case kindLanding, kindIntegration:
		task := 0
		if len(w.Phase.Tasks) > 0 {
			task = globalTask(w.Todo, w.Phase, len(w.Phase.Tasks))
		}
		return w.Phase, task, nil
	case kindClose:
		phase, name := closeCheckpointPhase(l.r.run, w.Todo)
		return change.Phase{Number: phase, Name: name}, 0, nil
	default:
		return w.Phase, w.Task, nil
	}
}

// checkpointUsage closes the lane's window or takes the usage the caller
// already summed. A replace keeps the last record's usage, and a close writes
// zero because its spend lives in Closeout.Usage.
func (l *lane) checkpointUsage(source usageSource, given Usage) Usage {
	switch source {
	case usageWindow:
		return l.closeWindow()
	case usageGiven:
		return given
	default:
		return Usage{}
	}
}

// checkpointRef names a lane checkpoint. A group lane puts its refs under its
// phase tag so teams never share a ref.
func (l *lane) checkpointRef(name string) string {
	if l.scope.tag == "" {
		return fmt.Sprintf("refs/good-vibes/%s/%s", l.r.opts.Slug, name)
	}
	return fmt.Sprintf("refs/good-vibes/%s/%s/%s", l.r.opts.Slug, l.scope.tag, name)
}

// integrationCheckpointName returns integrate-<group>, with a numeric suffix
// when the group already has one from an earlier approved round.
func integrationCheckpointName(checkpoints []Checkpoint, group string) string {
	base := "integrate-" + refToken(group)
	if base == "integrate-" {
		base = "integrate-group"
	}
	name := base
	for suffix := 2; checkpointNamed(checkpoints, name); suffix++ {
		name = fmt.Sprintf("%s-%d", base, suffix)
	}
	return name
}

// checkpointNamed reports whether a checkpoint already uses a name.
func checkpointNamed(checkpoints []Checkpoint, name string) bool {
	for _, checkpoint := range checkpoints {
		if checkpoint.Name == name {
			return true
		}
	}
	return false
}
