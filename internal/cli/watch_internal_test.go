package cli

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
)

// doneFrame is a finished run's view.
func doneFrame() watchFrame {
	return watchFrame{view: &runview.View{
		Slug: "rate-limit-api",
		Run: &orchestrate.Run{
			ID:     "20261111-120000-rate-limit-api",
			Status: orchestrate.Done,
		},
	}}
}

func TestWatchLoopHoldsAfterDone(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	loads := 0
	load := func() (watchFrame, error) {
		loads++
		if loads == 3 {
			cancel()
		}
		return doneFrame(), nil
	}

	err := watchLoop(ctx, &out, load, watchSettings{
		animate:  true,
		hold:     true,
		interval: time.Millisecond,
		width:    60,
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, loads, 3, "a held watcher keeps drawing after the run is done")
	assert.Contains(t, out.String(), "good-vibes watch  rate-limit-api")
}

func TestWatchLoopStopsAtDone(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	loads := 0
	load := func() (watchFrame, error) {
		loads++
		return doneFrame(), nil
	}

	err := watchLoop(context.Background(), &out, load, watchSettings{
		animate:  true,
		interval: time.Millisecond,
		width:    60,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, loads, "a watcher without hold exits when the run is done")
}

func TestWatchLoopRetriesFailedLoad(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	loads := 0
	load := func() (watchFrame, error) {
		loads++
		if loads == 1 {
			return watchFrame{}, errors.New("state.json: unexpected end of JSON input")
		}
		cancel()
		return doneFrame(), nil
	}

	err := watchLoop(ctx, &out, load, watchSettings{
		animate:  true,
		hold:     true,
		interval: time.Millisecond,
		width:    120,
	})
	require.NoError(t, err)
	assert.Equal(t, 2, loads, "a load failure is retried on the next tick")
	assert.Contains(t, out.String(), "error: state.json: unexpected end of JSON input")
}

func TestWatchLoopStillReturnsLoadError(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	want := errors.New("no state")
	load := func() (watchFrame, error) {
		return watchFrame{}, want
	}

	err := watchLoop(context.Background(), &out, load, watchSettings{width: 60})
	require.ErrorIs(t, err, want)
}

func TestWatchWidthWithoutTerminal(t *testing.T) {
	t.Parallel()
	assert.Equal(t, defaultWatchWidth, watchWidth(&bytes.Buffer{}, false))
}
