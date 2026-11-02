package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rolesForTest is a saved balanced lineup.
func rolesForTest() Roles {
	return Roles{
		Worker:    Role{Harness: "claude", Tier: "mid"},
		Reviewers: []Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}
}

// runnerForRoles builds the smallest runner applyRunRoles needs.
func runnerForRoles(saved, picked *Roles) *runner {
	return &runner{
		mode: Mode{
			Name: "balanced",
			Roles: Roles{
				Worker:    Role{Harness: "claude", Tier: "mid"},
				MaxRounds: 3,
			},
		},
		run: &Run{
			Roles: saved,
			Sessions: map[string]string{
				"worker":     "worker-session",
				"reviewer-1": "review-session",
			},
		},
		opts: Options{Roles: picked},
	}
}

func TestApplyRunRolesResumeKeepsSavedLineup(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	r := runnerForRoles(&saved, nil)

	require.NoError(t, r.applyRunRoles(true))

	assert.Equal(t, saved, r.mode.Roles)
	assert.Len(t, r.run.Sessions, 2, "an unchanged lineup keeps the pending conversations")
}

func TestApplyRunRolesResumeEqualPickedKeepsSessions(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	picked := rolesForTest()
	r := runnerForRoles(&saved, &picked)

	require.NoError(t, r.applyRunRoles(true))

	assert.Equal(t, saved, r.mode.Roles)
	assert.Len(t, r.run.Sessions, 2)
}

func TestApplyRunRolesResumeSameAgentsKeepsSavedBudget(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	picked := rolesForTest()
	picked.MaxRounds = 5
	r := runnerForRoles(&saved, &picked)

	require.NoError(t, r.applyRunRoles(true))

	assert.Equal(t, 3, r.mode.MaxRounds, "the saved run keeps its own budget")
	assert.Len(t, r.run.Sessions, 2)
}

func TestApplyRunRolesResumeChangedLineupStartsFresh(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	picked := Roles{
		Worker:    Role{Harness: "opencode", Tier: "mid"},
		Reviewers: []Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 5,
	}
	r := runnerForRoles(&saved, &picked)

	require.NoError(t, r.applyRunRoles(true))

	picked.MaxRounds = 3
	assert.Equal(t, picked, r.mode.Roles, "a changed lineup adopts the mode's budget")
	require.NotNil(t, r.run.Roles)
	assert.Equal(t, picked, *r.run.Roles)
	assert.Empty(t, r.run.Sessions, "a changed lineup cannot reuse the old conversations")
}

func TestApplyRunRolesNewRunUsesPickedLineup(t *testing.T) {
	t.Parallel()
	picked := rolesForTest()
	picked.Worker = Role{Harness: "opencode", Tier: "mid"}
	r := runnerForRoles(nil, &picked)

	require.NoError(t, r.applyRunRoles(false))

	assert.Equal(t, picked, r.mode.Roles)
	require.NotNil(t, r.run.Roles)
	assert.Equal(t, picked, *r.run.Roles)
}
