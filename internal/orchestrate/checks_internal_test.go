package orchestrate

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
)

// TestCheckRowsSurviveConcurrentSaves updates check rows from several
// goroutines at once, the way parallel gates in parallel lanes do, and checks
// that every update landed. Run it with -race to catch a write or encode
// outside the run lock.
func TestCheckRowsSurviveConcurrentSaves(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	store.Now = time.Now
	run, err := store.New("rate-limit-api", "careful", time.Now())
	require.NoError(t, err)
	const lanes = 2
	const checksPerLane = 4
	run.Group = &GroupState{
		Name: "group",
		Base: "base",
		Lanes: []LaneState{
			{Phase: 1, Status: LaneRunning},
			{Phase: 2, Status: LaneRunning},
		},
	}
	r := &runner{run: run, runs: store, opts: Options{Now: time.Now}}

	group := make([]*lane, lanes)
	checks := make([]config.CheckConfig, checksPerLane)
	for i := range checks {
		checks[i] = config.CheckConfig{Name: fmt.Sprintf("check-%d", i), Run: "true"}
	}
	for i := range group {
		state := &run.Group.Lanes[i]
		group[i] = &lane{
			r:     r,
			store: &groupProgress{r: r, index: i, state: state},
		}
		group[i].seedChecks(config.VerifyConfig{Checks: checks}, "verify-p1-t1-a1.log", &state.Checks)
	}

	var failures struct {
		sync.Mutex
		errs []error
	}
	var wg sync.WaitGroup
	for i := range group {
		for j := range checks {
			wg.Go(func() {
				err := group[i].updateChecks(
					&run.Group.Lanes[i].Checks,
					func(rows []CheckState) []CheckState {
						rows[j].State = CheckPassed
						rows[j].DurationMS = int64(j)
						return rows
					},
				)
				if err != nil {
					failures.Lock()
					failures.errs = append(failures.errs, err)
					failures.Unlock()
				}
			})
		}
	}
	wg.Wait()
	failures.Lock()
	errs := failures.errs
	failures.Unlock()
	require.Empty(t, errs)

	loaded, err := store.Load(run.ID)
	require.NoError(t, err)
	require.Len(t, loaded.Group.Lanes, lanes)
	for i, saved := range loaded.Group.Lanes {
		require.Len(t, saved.Checks, checksPerLane)
		for j, row := range saved.Checks {
			assert.Equal(t, CheckPassed, row.State, "lane %d check %d", i+1, j)
			assert.Equal(t, int64(j), row.DurationMS, "lane %d check %d", i+1, j)
			assert.Equal(t, "verify-p1-t1-a1.log", row.Log)
		}
	}
}
