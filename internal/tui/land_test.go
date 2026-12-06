package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/ship"
)

// landView builds a ready-to-fast-forward preflight for the landing screen.
func landView() ship.Preflight {
	return ship.Preflight{
		CurrentBranch: "main",
		Branch:        "gv/rate-limit-api",
		FastForward:   true,
		SafeBackups:   []string{"changes/rate-limit-api/proposal.md"},
		BackupDir:     ".good-vibes/runs/run-1/main-backup",
	}
}

// landOptions builds a ready landing screen that records applied actions.
func landOptions(applied *[]ship.Action) ship.ScreenOptions {
	return ship.ScreenOptions{
		Change:    "rate-limit-api",
		RunID:     "run-1",
		Branch:    "gv/rate-limit-api",
		Current:   "main",
		Grouping:  "task",
		Commits:   3,
		Preflight: landView(),
		Apply: func(action ship.Action) (*ship.Problem, error) {
			if applied != nil {
				*applied = append(*applied, action)
			}
			return nil, nil
		},
	}
}

func TestLandScreenShowsPreflightAndActions(t *testing.T) {
	t.Parallel()
	var applied []ship.Action
	model := newLandModel(landOptions(&applied))

	view := plain(model.View().Content)
	assert.Contains(t, view, "Land rate-limit-api")
	assert.Contains(t, view, "run run-1")
	assert.Contains(t, view, "gv/rate-limit-api")
	assert.Contains(t, view, "3 commit(s)")
	assert.Contains(t, view, "per task")
	assert.Contains(t, view, "✓ Ready to fast-forward into main")
	assert.Contains(t, view, "1 matching change file(s) will be backed up")
	assert.Contains(t, view, "Merge into main")
	assert.Contains(t, view, "Switch to branch gv/rate-limit-api")
	assert.Contains(t, view, "Keep on branch gv/rate-limit-api without switching")

	model.Update(press('m', "m"))
	assert.Equal(t, []ship.Action{ship.Merge}, applied)
	require.True(t, model.finished)
	require.NotNil(t, model.result)
	assert.Equal(t, ship.Merge, model.result.Action)
}

func TestLandScreenCyclesCommitGrouping(t *testing.T) {
	t.Parallel()
	counts := map[string]int{"task": 3, "phase": 2, "squash": 1}
	var replayed []string
	opts := landOptions(nil)
	opts.Cycle = func(grouping string) (int, error) {
		replayed = append(replayed, grouping)
		return counts[grouping], nil
	}
	model := newLandModel(opts)

	model.Update(press('p', "p"))
	assert.Equal(t, "phase", model.grouping)
	assert.Equal(t, 2, model.commits)
	view := plain(model.View().Content)
	assert.Contains(t, view, "2 commit(s)")
	assert.Contains(t, view, "per phase")

	model.Update(press('p', "p"))
	assert.Equal(t, "squash", model.grouping)
	assert.Equal(t, 1, model.commits)

	model.Update(press('p', "p"))
	assert.Equal(t, "task", model.grouping)
	assert.Equal(t, 3, model.commits)
	assert.Equal(t, []string{"phase", "squash", "task"}, replayed)
}

func TestLandScreenRecoveryOverwritesStaleFiles(t *testing.T) {
	t.Parallel()
	problem := &ship.Problem{
		Action:       ship.Merge,
		Summary:      "These files would be overwritten.",
		Files:        []ship.File{{Path: "changes/rate-limit-api/design.md", Reason: "edited in the main checkout"}},
		CanOverwrite: true,
	}
	var applied []ship.Action
	opts := landOptions(&applied)
	opts.Preflight = ship.Preflight{
		CurrentBranch: "main",
		Branch:        "gv/rate-limit-api",
		StaleChange:   []string{"changes/rate-limit-api/design.md"},
	}
	opts.Apply = func(action ship.Action) (*ship.Problem, error) {
		applied = append(applied, action)
		if action == ship.Overwrite {
			return nil, nil
		}
		return problem, nil
	}
	model := newLandModel(opts)

	model.Update(press('m', "m"))
	require.Nil(t, model.result)
	view := plain(model.View().Content)
	assert.Contains(t, view, "These files would be overwritten.")
	assert.Contains(t, view, "changes/rate-limit-api/design.md")
	assert.Contains(t, view, "Overwrite 1 stale file(s)")
	assert.Contains(t, view, "Re-check working tree")
	assert.Contains(t, view, "Keep on branch gv/rate-limit-api and exit")

	model.Update(press('o', "o"))
	assert.Equal(t, []ship.Action{ship.Merge, ship.Overwrite}, applied)
	require.True(t, model.finished)
	require.NotNil(t, model.result)
	assert.Equal(t, ship.Overwrite, model.result.Action)
}

func TestLandScreenRecoveryStashesConflicts(t *testing.T) {
	t.Parallel()
	problem := &ship.Problem{
		Action:   ship.Switch,
		Files:    []ship.File{{Path: "code.txt", Reason: "local edits overlap with the branch"}},
		CanStash: true,
	}
	var applied []ship.Action
	opts := landOptions(&applied)
	opts.Preflight = ship.Preflight{
		CurrentBranch:  "main",
		Branch:         "gv/rate-limit-api",
		DirtyConflicts: []string{"code.txt"},
	}
	opts.Apply = func(action ship.Action) (*ship.Problem, error) {
		applied = append(applied, action)
		if action == ship.Stash {
			return nil, nil
		}
		return problem, nil
	}
	model := newLandModel(opts)

	model.Update(press('c', "c"))
	view := plain(model.View().Content)
	assert.Contains(t, view, "code.txt")
	assert.Contains(t, view, "Stash 1 conflicting local file(s)")
	assert.Contains(t, view, "Re-check working tree")

	model.Update(press('s', "s"))
	assert.Equal(t, []ship.Action{ship.Switch, ship.Stash}, applied)
	require.True(t, model.finished)
	assert.Equal(t, ship.Stash, model.result.Action)
}

func TestLandScreenRecoveryUsesFreshPreflightCounts(t *testing.T) {
	t.Parallel()
	problem := &ship.Problem{
		Action:   ship.Switch,
		Files:    []ship.File{{Path: "base.txt", Reason: "local edits overlap with the branch"}},
		CanStash: true,
		Preflight: &ship.Preflight{
			CurrentBranch:  "main",
			Branch:         "gv/rate-limit-api",
			DirtyConflicts: []string{"base.txt"},
		},
	}
	var applied []ship.Action
	opts := landOptions(&applied)
	opts.Preflight = ship.Preflight{
		CurrentBranch:  "main",
		Branch:         "gv/rate-limit-api",
		SwitchBlockers: []string{"base.txt"},
		UnrelatedDirty: 1,
	}
	opts.Apply = func(action ship.Action) (*ship.Problem, error) {
		applied = append(applied, action)
		if action == ship.Stash {
			return nil, nil
		}
		return problem, nil
	}
	model := newLandModel(opts)

	ready := plain(model.View().Content)
	assert.NotContains(t, ready, "1 unrelated dirty file(s) will be left alone",
		"the ready view does not promise a switch leaves the file alone")
	assert.Contains(
		t,
		ready,
		"Switching to gv/rate-limit-api would need recovery for 1 file(s)",
	)

	model.Update(press('c', "c"))
	view := plain(model.View().Content)
	assert.Contains(t, view, "Stash 1 conflicting local file(s)")
	assert.NotContains(t, view, "Stash 0 conflicting local file(s)")

	model.Update(press('s', "s"))
	assert.Equal(t, []ship.Action{ship.Switch, ship.Stash}, applied)
}

func TestLandScreenConflictOffersSwitch(t *testing.T) {
	t.Parallel()
	problem := &ship.Problem{
		Action:    ship.Merge,
		Summary:   "Merging had conflicts; the merge was aborted.",
		Files:     []ship.File{{Path: "code.txt", Reason: "conflicts with the current branch"}},
		CanSwitch: true,
	}
	var applied []ship.Action
	opts := landOptions(&applied)
	opts.Apply = func(action ship.Action) (*ship.Problem, error) {
		applied = append(applied, action)
		if action == ship.Switch {
			return nil, nil
		}
		return problem, nil
	}
	model := newLandModel(opts)

	model.Update(press('m', "m"))
	view := plain(model.View().Content)
	assert.Contains(t, view, "Merging had conflicts")
	assert.Contains(t, view, "Switch to branch gv/rate-limit-api instead")
	assert.NotContains(t, view, "Re-check working tree")

	model.Update(press('c', "c"))
	assert.Equal(t, []ship.Action{ship.Merge, ship.Switch}, applied)
	require.True(t, model.finished)
	assert.Equal(t, ship.Switch, model.result.Action)
}

func TestLandScreenRecheckReturnsToReady(t *testing.T) {
	t.Parallel()
	problem := &ship.Problem{
		Action:       ship.Merge,
		Files:        []ship.File{{Path: "changes/rate-limit-api/design.md", Reason: "edited"}},
		CanOverwrite: true,
	}
	rechecked := 0
	var merged bool
	opts := landOptions(nil)
	opts.Problem = problem
	opts.Preflight = ship.Preflight{
		CurrentBranch: "main",
		Branch:        "gv/rate-limit-api",
		StaleChange:   []string{"changes/rate-limit-api/design.md"},
	}
	opts.Recheck = func() (ship.Preflight, error) {
		rechecked++
		return landView(), nil
	}
	opts.Apply = func(action ship.Action) (*ship.Problem, error) {
		if action == ship.Merge {
			merged = true
		}
		return nil, nil
	}
	model := newLandModel(opts)

	model.Update(press('r', "r"))
	assert.Equal(t, 1, rechecked)
	require.Nil(t, model.problem)
	view := plain(model.View().Content)
	assert.Contains(t, view, "✓ Ready to fast-forward into main")

	model.Update(press('m', "m"))
	assert.True(t, merged)
	require.True(t, model.finished)
}

func TestLandScreenKeepLeavesTheBranch(t *testing.T) {
	t.Parallel()
	model := newLandModel(landOptions(nil))

	model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.True(t, model.finished)
	require.NotNil(t, model.result)
	assert.Equal(t, ship.Keep, model.result.Action)
}

func TestLandScreenEnterChoosesHighlightedOption(t *testing.T) {
	t.Parallel()
	var applied []ship.Action
	model := newLandModel(landOptions(&applied))

	model.Update(press('j', "j"))
	model.Update(enter())
	assert.Equal(t, []ship.Action{ship.Switch}, applied)
	require.True(t, model.finished)
}

func TestLandScreenShowsSignatureStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		signed   bool
		sign     func(string) (int, error)
		want     string
		wantSign bool
	}{
		{
			name:     "unsigned with a sign hook",
			sign:     func(string) (int, error) { return 3, nil },
			want:     "unsigned",
			wantSign: true,
		},
		{
			name:     "already signed",
			signed:   true,
			sign:     func(string) (int, error) { return 3, nil },
			want:     "signed",
			wantSign: false,
		},
		{
			name:     "unsigned with nothing to replay",
			want:     "unsigned",
			wantSign: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			opts := landOptions(nil)
			opts.Signed = test.signed
			opts.Sign = test.sign
			model := newLandModel(opts)

			view := plain(model.View().Content)
			assert.Contains(t, view, "3 commit(s)  ·  per task  ·  "+test.want)
			if test.wantSign {
				assert.Contains(t, view, "Sign every commit")
			} else {
				assert.NotContains(t, view, "Sign every commit")
			}
		})
	}
}

func TestLandScreenSignsEveryCommit(t *testing.T) {
	t.Parallel()
	var got []string
	opts := landOptions(nil)
	opts.Grouping = "squash"
	opts.Sign = func(grouping string) (int, error) {
		got = append(got, grouping)
		return 5, nil
	}
	model := newLandModel(opts)

	_, cmd := model.Update(press('s', "s"))
	require.Nil(t, cmd)
	require.True(t, model.signing, "s opens the signing screen")
	view := plain(model.View().Content)
	assert.Contains(t, view, "Sign rate-limit-api")
	assert.Contains(t, view, "gv/rate-limit-api")
	assert.Contains(t, view, "Rewrite 3 commit(s) squash with your git signing key.",
		"the screen names the commit count and grouping it will rewrite")
	assert.Contains(t, view, "Sign every commit")
	assert.Contains(t, view, "Back to the landing screen")

	_, cmd = model.Update(enter())
	require.NotNil(t, cmd, "confirming goes through tea.Exec")
	assert.True(t, model.busy)

	request := model.signRequest()
	require.NoError(t, request.Run())
	assert.Equal(t, []string{"squash"}, got, "the signing run gets the current grouping")
	assert.Equal(t, 5, request.commits)

	_, cmd = model.Update(signDoneMsg{commits: request.commits})
	assert.Nil(t, cmd)
	assert.False(t, model.signing)
	assert.False(t, model.busy)
	assert.True(t, model.signed)
	assert.Equal(t, 5, model.commits)
	view = plain(model.View().Content)
	assert.Contains(t, view, "5 commit(s)  ·  squash  ·  signed")
	assert.NotContains(t, view, "unsigned")
	assert.NotContains(t, view, "Sign every commit", "a signed branch hides the option")
	assert.Contains(t, view, "signed 5 commit(s) squash")
}

func TestLandScreenSigningBacksOut(t *testing.T) {
	t.Parallel()
	called := false
	opts := landOptions(nil)
	opts.Sign = func(string) (int, error) {
		called = true
		return 3, nil
	}
	model := newLandModel(opts)

	model.Update(press('s', "s"))
	require.True(t, model.signing)
	model.Update(press('b', "b"))
	assert.False(t, model.signing, "b returns to the ready view")
	assert.False(t, model.busy)
	assert.False(t, called, "leaving the screen never signs")
	assert.Contains(t, plain(model.View().Content), "Sign every commit")

	// The selection reaches Back and enter chooses it.
	model.Update(press('s', "s"))
	model.Update(press('j', "j"))
	require.Equal(t, 1, model.cursor)
	_, cmd := model.Update(enter())
	assert.Nil(t, cmd)
	assert.False(t, model.signing)
	assert.False(t, called)

	// Esc backs out too.
	model.Update(press('s', "s"))
	model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, model.signing)
	assert.False(t, called)
}

func TestLandScreenSigningErrorKeepsScreen(t *testing.T) {
	t.Parallel()
	opts := landOptions(nil)
	opts.Sign = func(string) (int, error) {
		return 0, errors.New("gpg: signing failed: No secret key")
	}
	model := newLandModel(opts)

	model.Update(press('s', "s"))
	_, cmd := model.Update(enter())
	require.NotNil(t, cmd)

	_, cmd = model.Update(signDoneMsg{err: errors.New("gpg: signing failed: No secret key")})
	assert.Nil(t, cmd)
	assert.True(t, model.signing, "an error keeps the signing screen open")
	assert.False(t, model.busy)
	assert.False(t, model.signed)
	view := plain(model.View().Content)
	assert.Contains(t, view, "gpg: signing failed: No secret key")
	assert.Contains(t, view, "Sign every commit", "a failed run can be retried")

	// Retrying issues another exec command.
	_, cmd = model.Update(press('s', "s"))
	assert.NotNil(t, cmd)
	assert.True(t, model.busy)
}

func TestLandScreenRecoveryKeepsSForStash(t *testing.T) {
	t.Parallel()
	var applied []ship.Action
	problem := &ship.Problem{
		Action:   ship.Merge,
		Summary:  "These files would be overwritten.",
		Files:    []ship.File{{Path: "code.txt", Reason: "local edits overlap with the branch"}},
		CanStash: true,
	}
	opts := landOptions(&applied)
	opts.Preflight = ship.Preflight{
		CurrentBranch:  "main",
		Branch:         "gv/rate-limit-api",
		DirtyConflicts: []string{"code.txt"},
	}
	opts.Sign = func(string) (int, error) {
		t.Error("the recovery view must not sign")
		return 0, nil
	}
	opts.Apply = func(action ship.Action) (*ship.Problem, error) {
		applied = append(applied, action)
		if action == ship.Stash {
			return nil, nil
		}
		return problem, nil
	}
	model := newLandModel(opts)

	model.Update(press('m', "m"))
	require.NotNil(t, model.problem)
	view := plain(model.View().Content)
	assert.NotContains(t, view, "Sign every commit", "the recovery view keeps s for the stash")
	assert.Contains(t, view, "Stash 1 conflicting local file(s)")

	model.Update(press('s', "s"))
	assert.False(t, model.signing)
	assert.Equal(t, []ship.Action{ship.Merge, ship.Stash}, applied)
}

func TestLandScreenOpenPR(t *testing.T) {
	t.Parallel()
	called := 0
	opts := landOptions(nil)
	opts.PRLabel = "Open draft PR against main"
	opts.OpenPR = func() (ship.PRResult, error) {
		called++
		return ship.PRResult{
			Number: 42,
			URL:    "https://github.com/acme/widget/pull/42",
			Base:   "main",
		}, nil
	}
	model := newLandModel(opts)

	view := plain(model.View().Content)
	assert.Contains(t, view, "Open draft PR against main")
	assert.Contains(t, view, "[ o ]")

	_, cmd := model.Update(press('o', "o"))
	require.NotNil(t, cmd, "o routes OpenPR through tea.Exec")
	assert.True(t, model.busy)

	req := model.publishRequest()
	require.NoError(t, req.Run())
	assert.Equal(t, 1, called)
	assert.Equal(t, 42, req.pr.Number)

	_, cmd = model.Update(publishDoneMsg{pr: req.pr})
	require.NotNil(t, cmd, "successful OpenPR quits the landing screen")
	assert.False(t, model.busy)
	assert.True(t, model.finished)
	require.NotNil(t, model.result)
	assert.Equal(t, ship.OpenPR, model.result.Action)
	require.NotNil(t, model.result.PR)
	assert.Equal(t, "https://github.com/acme/widget/pull/42", model.result.PR.URL)
}

func TestLandScreenOpenPRErrorKeepsScreen(t *testing.T) {
	t.Parallel()
	opts := landOptions(nil)
	opts.PRLabel = "Open PR against main"
	opts.OpenPR = func() (ship.PRResult, error) {
		return ship.PRResult{}, errors.New("push failed: remote rejected")
	}
	model := newLandModel(opts)

	_, cmd := model.Update(press('o', "o"))
	require.NotNil(t, cmd)
	assert.True(t, model.busy)

	_, cmd = model.Update(publishDoneMsg{err: errors.New("push failed: remote rejected")})
	assert.Nil(t, cmd, "error returns to ready view instead of quitting")
	assert.False(t, model.busy)
	assert.False(t, model.finished)
	assert.Nil(t, model.result)

	view := plain(model.View().Content)
	assert.Contains(t, view, "push failed: remote rejected")
	assert.Contains(t, view, "Open PR against main")

	// Person can retry or keep the branch.
	_, cmd = model.Update(press('o', "o"))
	require.NotNil(t, cmd)
	_, _ = model.Update(publishDoneMsg{err: errors.New("still failing")})
	_, cmd = model.Update(press('b', "b"))
	require.NotNil(t, cmd)
	assert.True(t, model.finished)
	require.NotNil(t, model.result)
	assert.Equal(t, ship.Keep, model.result.Action)
}

func TestLandScreenRecoveryKeepsOForOverwrite(t *testing.T) {
	t.Parallel()
	var applied []ship.Action
	problem := &ship.Problem{
		Action:       ship.Merge,
		Summary:      "These files would be overwritten.",
		Files:        []ship.File{{Path: "changes/rate-limit-api/design.md", Reason: "edited in the main checkout"}},
		CanOverwrite: true,
	}
	opts := landOptions(&applied)
	opts.Preflight = ship.Preflight{
		CurrentBranch: "main",
		Branch:        "gv/rate-limit-api",
		StaleChange:   []string{"changes/rate-limit-api/design.md"},
	}
	opts.OpenPR = func() (ship.PRResult, error) {
		t.Error("recovery view must not call OpenPR")
		return ship.PRResult{}, nil
	}
	opts.Apply = func(action ship.Action) (*ship.Problem, error) {
		applied = append(applied, action)
		if action == ship.Overwrite {
			return nil, nil
		}
		return problem, nil
	}
	model := newLandModel(opts)

	model.Update(press('m', "m"))
	require.NotNil(t, model.problem)
	view := plain(model.View().Content)
	assert.NotContains(t, view, "Open PR")
	assert.Contains(t, view, "Overwrite 1 stale file(s)")

	model.Update(press('o', "o"))
	assert.Equal(t, []ship.Action{ship.Merge, ship.Overwrite}, applied)
	assert.True(t, model.finished)
}

func TestLandScreenOffersPRAfterMerge(t *testing.T) {
	t.Parallel()
	opts := landOptions(new([]ship.Action))
	opts.BranchPRLabel = "Open PR for feature/x against main"
	opened := 0
	opts.OpenBranchPR = func() (ship.PRResult, error) {
		opened++
		return ship.PRResult{Number: 7, URL: "https://github.com/acme/widget/pull/7", Base: "main"}, nil
	}
	model := newLandModel(opts)

	_, cmd := model.Update(press('m', "m"))
	assert.Nil(t, cmd, "a merge keeps the screen open for the PR step")
	assert.True(t, model.landed)
	assert.False(t, model.finished)
	view := plain(model.View().Content)
	assert.Contains(t, view, "Merged")
	assert.Contains(t, view, "Open PR for feature/x against main")

	_, cmd = model.Update(press('o', "o"))
	require.NotNil(t, cmd)
	req := model.publishRequest()
	require.NoError(t, req.Run())
	assert.Equal(t, 1, opened)

	_, cmd = model.Update(publishDoneMsg{pr: req.pr})
	require.NotNil(t, cmd, "opening the PR ends the screen")
	require.NotNil(t, model.result)
	assert.Equal(t, ship.Merge, model.result.Action, "the merge stays the landing's action")
	require.NotNil(t, model.result.PR)
	assert.Equal(t, 7, model.result.PR.Number)
}

func TestLandScreenDoneAfterMergeKeepsMergeResult(t *testing.T) {
	t.Parallel()
	opts := landOptions(new([]ship.Action))
	opts.OpenBranchPR = func() (ship.PRResult, error) {
		t.Error("done must not open a PR")
		return ship.PRResult{}, nil
	}
	model := newLandModel(opts)
	_, _ = model.Update(press('m', "m"))

	_, cmd := model.Update(press('d', "d"))

	require.NotNil(t, cmd)
	require.NotNil(t, model.result)
	assert.Equal(t, ship.Merge, model.result.Action)
	assert.Nil(t, model.result.PR)
}

func TestLandScreenMergeEndsWithoutBranchPR(t *testing.T) {
	t.Parallel()
	opts := landOptions(new([]ship.Action))
	model := newLandModel(opts)

	_, cmd := model.Update(press('m', "m"))

	require.NotNil(t, cmd, "with no PR step a merge ends the screen as before")
	assert.True(t, model.finished)
}

func TestLandScreenListsSignBeforeMerge(t *testing.T) {
	t.Parallel()
	opts := landOptions(nil)
	opts.Sign = func(string) (int, error) { return 1, nil }
	opts.OpenPR = func() (ship.PRResult, error) { return ship.PRResult{}, nil }
	model := newLandModel(opts)

	var actions []ship.Action
	for _, option := range model.options() {
		actions = append(actions, option.action)
	}

	assert.Equal(
		t,
		[]ship.Action{ship.Sign, ship.Merge, ship.Switch, ship.OpenPR, ship.Keep},
		actions,
		"the menu follows the flow: sign, merge, open the PR",
	)
}

// landLine returns the first plain line that starts with prefix.
func landLine(view, prefix string) string {
	for line := range strings.SplitSeq(view, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

func TestLandScreenHeaderAndMetadataAlign(t *testing.T) {
	t.Parallel()
	model := newLandModel(landOptions(nil))

	view := plain(model.View().Content)
	lines := strings.Split(view, "\n")
	require.GreaterOrEqual(t, len(lines), 4)

	assert.True(
		t,
		strings.HasSuffix(strings.TrimRight(lines[0], " "), "run run-1"),
		"the run ID sits at the right edge of the header",
	)
	assert.Equal(
		t,
		strings.Repeat("─", contentMaxWidth),
		lines[1],
		"the header rule spans the reading width",
	)

	branch := landLine(view, "Branch")
	target := landLine(view, "Target")
	status := landLine(view, "Status")
	require.NotEmpty(t, branch)
	require.NotEmpty(t, target)
	require.NotEmpty(t, status)
	assert.Equal(t, "gv/rate-limit-api", strings.TrimSpace(branch[landMetaLabelWidth+2:]))
	assert.Equal(t, "main", strings.TrimSpace(target[landMetaLabelWidth+2:]))
	assert.Equal(
		t,
		"3 commit(s)  ·  per task  ·  unsigned",
		strings.TrimSpace(status[landMetaLabelWidth+2:]),
	)
}

func TestLandScreenActionsCarryTheirKeys(t *testing.T) {
	t.Parallel()
	model := newLandModel(landOptions(nil))

	view := plain(model.View().Content)
	for _, key := range []string{"[ m ]", "[ c ]", "[ b/esc ]"} {
		assert.Contains(t, view, key)
	}
	assert.NotContains(t, view, "(m)", "keys live on the action rows now")

	lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
	assert.Equal(
		t,
		"↑/↓ move  enter choose",
		lines[len(lines)-1],
		"the footer stays plain and does not repeat action keys",
	)
}

func TestLandScreenGroupingHintWhenCycling(t *testing.T) {
	t.Parallel()
	opts := landOptions(nil)
	opts.Cycle = func(string) (int, error) { return 3, nil }
	model := newLandModel(opts)

	lines := strings.Split(strings.TrimRight(plain(model.View().Content), "\n"), "\n")
	assert.Equal(
		t,
		"↑/↓ move  enter choose  p grouping",
		lines[len(lines)-1],
		"the footer adds grouping only while the branch can replay",
	)
}

func TestLandScreenHonorsTerminalWidth(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		width int
		want  int
	}{
		{name: "wide caps at reading width", width: 180, want: contentMaxWidth},
		{name: "narrow keeps its width", width: 60, want: 60},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			model := newLandModel(landOptions(nil))
			model.Update(tea.WindowSizeMsg{Width: test.width})

			for line := range strings.SplitSeq(plain(model.View().Content), "\n") {
				assert.LessOrEqual(t, lipgloss.Width(line), test.want)
			}
		})
	}
}

func TestLandScreenSigningUsesSharedLayout(t *testing.T) {
	t.Parallel()
	opts := landOptions(nil)
	opts.Sign = func(string) (int, error) { return 3, nil }
	model := newLandModel(opts)

	model.Update(press('s', "s"))
	view := plain(model.View().Content)

	assert.True(t, strings.HasPrefix(view, "Sign rate-limit-api"))
	assert.Contains(t, view, "run run-1")
	assert.Equal(
		t,
		"gv/rate-limit-api",
		strings.TrimSpace(landLine(view, "Branch")[landMetaLabelWidth+2:]),
	)
	assert.Contains(t, view, "[ enter/s ]")
	assert.Contains(t, view, "[ b/esc ]")

	lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
	assert.Equal(t, "↑/↓ move  enter choose", lines[len(lines)-1])
}

func TestLandScreenLandedUsesSharedLayout(t *testing.T) {
	t.Parallel()
	opts := landOptions(new([]ship.Action))
	opts.BranchPRLabel = "Open PR for feature/x against main"
	opts.OpenBranchPR = func() (ship.PRResult, error) { return ship.PRResult{}, nil }
	model := newLandModel(opts)

	model.Update(press('m', "m"))
	view := plain(model.View().Content)

	assert.True(t, strings.HasPrefix(view, "Landed rate-limit-api"))
	assert.Contains(t, view, "run run-1")
	assert.Equal(
		t,
		"merged",
		strings.TrimSpace(landLine(view, "Status")[landMetaLabelWidth+2:]),
	)
	assert.Contains(t, view, "✓ Merged gv/rate-limit-api into main")
	assert.Contains(t, view, "[ o ]")
	assert.Contains(t, view, "[ d/esc ]")
}
