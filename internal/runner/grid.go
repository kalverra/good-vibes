package runner

import (
	"context"
	"fmt"
	"slices"
	"sync"
)

// Grid is the run's shared, locked slot table. Lanes call Show to place an
// agent's terminal in its role's reserved pane; Grid calls herdr-app.
type Grid struct {
	mu    sync.Mutex
	wall  Wall
	shown map[string]string
	app   *appClient
	hc    *coreClient
	opts  WallOptions
	save  func(Wall) error
}

// NewGrid builds a shared Grid around an opened Wall. save persists updated
// slot claims to the run record when non-nil.
func NewGrid(wall Wall, opts WallOptions, save func(Wall) error) *Grid {
	hc := &coreClient{command: execHC}
	if opts.CoreCommand != nil {
		hc.command = opts.CoreCommand
	}
	app := &appClient{command: execHerdrApp}
	if opts.AppCommand != nil {
		app.command = opts.AppCommand
	}
	return &Grid{
		wall:  cloneWall(wall),
		shown: map[string]string{},
		app:   app,
		hc:    hc,
		opts:  opts,
		save:  save,
	}
}

// Wall returns a snapshot of the grid's current Wall record.
func (g *Grid) Wall() Wall {
	if g == nil {
		return Wall{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return cloneWall(g.wall)
}

// Show displays terminal in role's slot. It reuses role's existing slot, claims
// the lowest-index free slot, or splits the last slot down if all slots are
// taken. Repeat calls for the same role and terminal are skipped by the memo.
func (g *Grid) Show(ctx context.Context, role, terminal string) error {
	if g == nil || role == "" || terminal == "" {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.wall.Slots) == 0 {
		return nil
	}
	if g.shown[role] == terminal {
		return nil
	}

	idx := -1
	for i, s := range g.wall.Slots {
		if s.Role == role {
			idx = i
			break
		}
	}
	claimed := false
	grew := false
	if idx == -1 {
		for i, s := range g.wall.Slots {
			if s.Role == "" {
				idx = i
				g.wall.Slots[i].Role = role
				claimed = true
				break
			}
		}
	}
	if idx == -1 {
		last := g.wall.Slots[len(g.wall.Slots)-1]
		newIdx := len(g.wall.Slots)
		res, err := g.app.splitPane(ctx, last.Pane, "down", slotArgv(newIdx))
		if err != nil {
			return fmt.Errorf("grow wall grid for %s: %w", role, err)
		}
		if err := labelSlot(ctx, g.hc, res.Terminal, g.opts); err != nil {
			cleanupTerminals(ctx, g.hc, []string{res.Terminal})
			return fmt.Errorf("label grown wall slot %d: %w", newIdx, err)
		}
		g.wall.Slots = append(g.wall.Slots, Slot{
			Role:     role,
			Pane:     res.Pane,
			Terminal: res.Terminal,
		})
		idx = newIdx
		claimed = true
		grew = true
	}

	if err := g.app.showTerminal(ctx, terminal, g.wall.Slots[idx].Pane); err != nil {
		if claimed {
			g.wall.Slots[idx].Role = ""
			if grew && g.save != nil {
				_ = g.save(cloneWall(g.wall))
			}
		}
		return err
	}

	g.shown[role] = terminal
	if claimed && g.save != nil {
		if err := g.save(cloneWall(g.wall)); err != nil {
			return err
		}
	}
	return nil
}

func cloneWall(w Wall) Wall {
	return Wall{
		Space: w.Space,
		Tab:   w.Tab,
		Slots: slices.Clone(w.Slots),
	}
}
