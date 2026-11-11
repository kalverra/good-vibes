package runner

// The run wall relies on Herdr behavior checked by hand on 2026-11-11 against
// hc 0.1.20 and herdr-app 0.1.15:
//
//   - A child started with `hc run` that carries herdr.space and herdr.tab
//     labels gets a pane, even though its parent is the run terminal.
//   - Herdr keeps the ids as given. An unknown id becomes a new space or tab
//     with exactly that id; it is not replaced with one of Herdr's own.
//   - The first labeled child opens an unnamed space and tab at its folder.
//     Each later child with the same labels joins that tab as a new pane,
//     appended on the right with equal width.
//   - Adoption does not take focus: the selected space, tab, and focused pane
//     stay where the person left them.
//   - A labeled child keeps the parent it started with and still ends when
//     that parent ends (die_with_parent), like any other child.
//   - kill then rm on a kept terminal ends the program, closes its pane at
//     once, and removes the record. Keep replaces only a terminal lost to a
//     core crash, not one that was killed. The tab and space close only when
//     their last pane goes.
//
// The wall is therefore the worktree-space branch: a watch pane at the run
// worktree holds the tab open, and every agent joins it as a pane.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/kalverra/good-vibes/internal/herdr"
)

const (
	// wallReadBackTimeout bounds the wait for Herdr to report the labels it
	// adopted for the watch terminal.
	wallReadBackTimeout = 5 * time.Second
	// wallPoll is how often the read-back asks hc for the terminal.
	wallPoll = 100 * time.Millisecond
)

// Wall is the Herdr space and tab a run shows its agents in. Terminal is the
// watch pane that holds the tab open while agents are replaced.
type Wall struct {
	Space    string `json:"space"`
	Tab      string `json:"tab"`
	Terminal string `json:"terminal"`
}

// WallOptions configures the run's wall.
type WallOptions struct {
	// Worktree is the run worktree. The watch pane starts in it, so an unnamed
	// space is named after the worktree's folder.
	Worktree string
	// Project is the project root the watch command reads its run record from.
	Project string
	// RunID identifies the run in terminal labels and in the watcher's --run.
	RunID string
	// Change is the change slug. It names the watch terminal and labels it.
	Change string
	// Watch is the argv of the watcher, usually the good-vibes binary. Empty
	// means no wall.
	Watch []string
	// Environ supplies the Herdr variables. The wall opens only in the desktop
	// app, never the legacy multiplexer or a plain terminal.
	Environ []string
	// CoreCommand runs one hc invocation and returns both streams. Nil execs
	// the hc binary. Tests inject a fake.
	CoreCommand hcCommand
}

// OpenWall reuses prev when its terminal is live and carries gv.run=opts.RunID.
// Otherwise it starts the watch pane and returns the ids Herdr adopted. An
// empty Watch means no wall, and so does a target other than the desktop app.
func OpenWall(ctx context.Context, opts WallOptions, prev *Wall) (Wall, error) {
	if len(opts.Watch) == 0 {
		return Wall{}, nil
	}
	if herdr.Detect(opts.Environ).Kind != herdr.TargetCore {
		return Wall{}, nil
	}
	if opts.RunID == "" {
		return Wall{}, errors.New("wall needs a run id")
	}
	if opts.Worktree == "" {
		return Wall{}, errors.New("wall needs a worktree")
	}
	client := &coreClient{command: hcCommand(execHC)}
	if opts.CoreCommand != nil {
		client.command = opts.CoreCommand
	}
	if prev != nil && prev.Terminal != "" {
		wall, live, err := readWall(ctx, client, *prev, opts.RunID)
		if err != nil {
			return Wall{}, err
		}
		if live {
			return wall, nil
		}
	}
	return startWall(ctx, client, opts)
}

// startWall starts the watch pane and reads back the ids Herdr adopted.
func startWall(ctx context.Context, client *coreClient, opts WallOptions) (Wall, error) {
	space, tab := wallIDs(opts.RunID)
	args := []string{
		"run", "--bg", "--json", "--no-notify",
		"--name", agentName(opts.Change, "wall", 0),
		"--cwd", opts.Worktree,
		"--label", "herdr.space=" + space,
		"--label", "herdr.tab=" + tab,
		"--label", "gv.run=" + opts.RunID,
		"--label", "gv.role=wall",
	}
	if opts.Change != "" {
		args = append(args, "--label", "gv.change="+opts.Change)
	}
	args = append(args, "--")
	args = append(args, wallWatchArgv(opts)...)
	data, err := client.call(ctx, args...)
	if err != nil {
		return Wall{}, fmt.Errorf("open run wall: %w", err)
	}
	var terminal terminalInfo
	if err := decodeHC([]string{"run"}, data, &terminal); err != nil {
		return Wall{}, err
	}
	if terminal.Address == "" {
		return Wall{}, errors.New("open run wall: hc run returned no terminal address")
	}
	return readWallBack(ctx, client, Wall{Space: space, Tab: tab, Terminal: terminal.Address})
}

// wallWatchArgv builds the watch command the pane runs. Watch is the argv
// prefix, so a person can point it at another build.
func wallWatchArgv(opts WallOptions) []string {
	argv := append([]string{}, opts.Watch...)
	argv = append(argv, "--dir", opts.Project, "watch")
	if opts.Change != "" {
		argv = append(argv, opts.Change)
	}
	return append(argv, "--run", opts.RunID, "--hold")
}

// wallIDs proposes the space and tab ids for one run. The same run id always
// maps to the same ids, so a resume can find what Herdr adopted.
func wallIDs(runID string) (space, tab string) {
	sum := sha256.Sum256([]byte(runID))
	id := "gv-" + hex.EncodeToString(sum[:6])
	return id, id + "-w"
}

// readWall reads a saved wall's terminal. live is false when the terminal is
// gone, finished, or belongs to another run, so the caller opens a new wall.
func readWall(ctx context.Context, client *coreClient, prev Wall, runID string) (Wall, bool, error) {
	args := []string{"get", prev.Terminal, "--json"}
	data, err := client.call(ctx, args...)
	if err != nil {
		if isNotFound(err) {
			return Wall{}, false, nil
		}
		return Wall{}, false, fmt.Errorf("read run wall terminal %s: %w", prev.Terminal, err)
	}
	var terminal terminalInfo
	if err := decodeHC(args, data, &terminal); err != nil {
		return Wall{}, false, err
	}
	if terminal.State != "live" || terminal.Labels["gv.run"] != runID {
		return Wall{}, false, nil
	}
	wall := prev
	if terminal.Labels["herdr.space"] != "" {
		wall.Space = terminal.Labels["herdr.space"]
	}
	if terminal.Labels["herdr.tab"] != "" {
		wall.Tab = terminal.Labels["herdr.tab"]
	}
	return wall, true, nil
}

// readWallBack waits for the watch terminal to report both herdr labels, so
// the agents join the ids Herdr actually keeps.
func readWallBack(ctx context.Context, client *coreClient, wall Wall) (Wall, error) {
	ctx, cancel := context.WithTimeout(ctx, wallReadBackTimeout)
	defer cancel()
	args := []string{"get", wall.Terminal, "--json"}
	for {
		data, err := client.call(ctx, args...)
		if err != nil {
			return Wall{}, fmt.Errorf("read run wall terminal %s: %w", wall.Terminal, err)
		}
		var terminal terminalInfo
		if err := decodeHC(args, data, &terminal); err != nil {
			return Wall{}, err
		}
		if terminal.Labels["herdr.space"] != "" && terminal.Labels["herdr.tab"] != "" {
			wall.Space = terminal.Labels["herdr.space"]
			wall.Tab = terminal.Labels["herdr.tab"]
			return wall, nil
		}
		select {
		case <-ctx.Done():
			return Wall{}, fmt.Errorf(
				"run wall terminal %s has no herdr labels: %w",
				wall.Terminal,
				ctx.Err(),
			)
		case <-time.After(wallPoll):
		}
	}
}
