package herdr

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The panel's space policy lives in JavaScript. These tests load spaces.js with
// stubbed Herdr APIs, so a change to what the panel owns is checked here and,
// once installed, by `herdr-app check`.

const modStubHerdr = `export const state = {
  spaces: [],
  panes: [],
  store: {},
  calls: [],
  clicks: [],
  execCode: 0,
};

export function spaces() {
  return state.spaces;
}

export function panes() {
  return state.panes;
}

export function focused() {
  return null;
}

export function shared(key) {
  return state.store[key];
}

export function setShared(key, value) {
  state.store[key] = value;
}

export function run(command, args) {
  state.calls.push({ command, args: args ?? {} });
}

export async function exec() {
  return { code: state.execCode, stdout: "", stderr: "" };
}

export function theme() {
  return {};
}

export function recordClick(fn) {
  state.clicks.push(fn);
}
`

const modStubGPUI = `import { recordClick } from "herdr";

function element() {
  const target = {};
  const proxy = new Proxy(target, {
    get(t, prop) {
      if (prop === "on_click") {
        return (fn) => {
          recordClick(fn);
          t.click = fn;
          return proxy;
        };
      }
      if (prop === "hover") {
        return (fn) => {
          if (typeof fn === "function") fn(proxy);
          return proxy;
        };
      }
      if (prop === "child") return () => proxy;
      return () => proxy;
    },
  });
  return proxy;
}

export function div() {
  return element();
}
`

const modStubHFlex = `import { div } from "gpui-kit";

export function h_flex() {
  return div();
}
`

const modDriver = `import { state } from "herdr";
import { syncSpaces, worktreeButton, laneWorktreeButton } from "./spaces.js";

const scenario = process.argv[2];
const runID = "run-1";
const worktree = "/repo/.good-vibes/worktrees/run-1";

const settle = () => new Promise((resolve) => setTimeout(resolve, 30));
const report = () => ({ calls: state.calls, store: state.store });

function entry(wall) {
  return { id: runID, worktree, status: "running", wall };
}

function feed(run) {
  return { changes: () => [{ slug: "a-change", run }] };
}

function projectSpace() {
  return [
    {
      id: "sp-project",
      name: "repo",
      named: true,
      folder: "/repo",
      tabs: [{ id: "tb-run" }, { id: "tb-other" }],
    },
  ];
}

if (scenario === "same-tab") {
  state.spaces = projectSpace();
  // A native agent pane reports the worktree as its cwd, so a worktree-cwd
  // lookup would resolve the project space while naming some other space.
  state.spaces.push({ id: "sp-new", name: "gv a-change", named: true, folder: worktree, tabs: [{ id: "tb-new" }] });
  state.panes = [{ pane: "p1", terminal: "t1", cwd: worktree, tab: "tb-new" }];
  state.execCode = 1; // the worktree is gone, as after a commit
  syncSpaces(feed(entry({ space: "sp-project", tab: "tb-run", run_tab: true })));
  await settle();
  worktreeButton(entry({ space: "sp-project", tab: "tb-run", run_tab: true }));
  const click = state.clicks.at(-1);
  if (click) click({}, { stop_propagation() {} });
  console.log(JSON.stringify(report()));
} else if (scenario === "legacy") {
  state.spaces = [
    { id: "sp-wall", name: "run-1", named: false, folder: worktree, tabs: [{ id: "tb-wall" }] },
  ];
  syncSpaces(feed(entry({ space: "sp-wall", tab: "tb-wall" })));
  await settle();
  worktreeButton(entry({ space: "sp-wall", tab: "tb-wall" }));
  const click = state.clicks.at(-1);
  if (click) click({}, { stop_propagation() {} });
  console.log(JSON.stringify(report()));
} else if (scenario === "legacy-gone") {
  state.spaces = [
    { id: "sp-wall", name: "gv a-change", named: true, folder: worktree, tabs: [{ id: "tb-wall" }] },
  ];
  state.execCode = 1; // the worktree is gone
  syncSpaces(feed(entry({ space: "sp-wall", tab: "tb-wall" })));
  await settle();
  console.log(JSON.stringify(report()));
} else if (scenario === "lane") {
  state.spaces = projectSpace();
  laneWorktreeButton(entry(null), { phase: 2, team: "p2", worktree: worktree + "-p2" });
  const click = state.clicks.at(-1);
  if (click) click({}, { stop_propagation() {} });
  console.log(JSON.stringify(report()));
} else {
  console.error("unknown scenario " + scenario);
  process.exit(2);
}
`

// modModule writes a throwaway node module root with stub Herdr packages and
// the embedded spaces.js, then returns its path.
func modModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	stub := func(name, source string) {
		write(filepath.Join("node_modules", name, "package.json"),
			`{"name":"`+name+`","version":"1.0.0","type":"module","main":"index.js"}`)
		write(filepath.Join("node_modules", name, "index.js"), source)
	}
	stub("herdr", modStubHerdr)
	stub("gpui-kit", modStubGPUI)
	stub("gpui-base", modStubHFlex)

	spaces, err := modContent.ReadFile("mod/spaces.js")
	require.NoError(t, err)
	write("spaces.js", string(spaces))
	write("driver.mjs", modDriver)
	return dir
}

type modCall struct {
	Command string         `json:"command"`
	Args    map[string]any `json:"args"`
}

type modStoreEntry struct {
	Folder  string `json:"folder"`
	Space   any    `json:"space"`
	Claimed bool   `json:"claimed"`
	Closed  bool   `json:"closed"`
}

type modReport struct {
	Calls []modCall `json:"calls"`
	// Store is the mod's shared state, keyed by key and then by record name.
	Store map[string]map[string]modStoreEntry `json:"store"`
}

// owned returns the mod's worktree-space records.
func (r modReport) owned() map[string]modStoreEntry {
	return r.Store["good-vibes.worktree-spaces"]
}

// runModScenario loads the panel's spaces.js under stubs and returns what it
// recorded: app commands in order and the shared ownership records.
func runModScenario(t *testing.T, scenario string) modReport {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH; the panel's JavaScript policy needs it")
	}
	dir := modModule(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, filepath.Join(dir, "driver.mjs"), scenario) //nolint:gosec // test harness
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "driver output: %s", out)
	var report modReport
	require.NoError(t, json.Unmarshal(out, &report), string(out))
	return report
}

func commands(report modReport) []string {
	out := make([]string, 0, len(report.Calls))
	for _, call := range report.Calls {
		out = append(out, call.Command)
	}
	return out
}

func TestModSameTabWallOwnsNoSpace(t *testing.T) {
	t.Parallel()
	report := runModScenario(t, "same-tab")

	assert.Empty(t, report.owned(), "a shared-tab wall claims no space")
	assert.NotContains(t, commands(report), "space.rename")
	assert.NotContains(t, commands(report), "space.close")
	assert.NotContains(t, commands(report), "space.new", "a live wall never opens a space")

	// The Worktree button selects the recorded run space and tab, without an
	// ownership record, even though a native pane reports the worktree folder.
	require.Len(t, report.Calls, 2)
	assert.Equal(t, "space.select", report.Calls[0].Command)
	assert.Equal(t, "sp-project", report.Calls[0].Args["id"])
	assert.Equal(t, "tab.select", report.Calls[1].Command)
	assert.Equal(t, "tb-run", report.Calls[1].Args["id"])
}

func TestModLegacyWallIsStillClaimedAndSelected(t *testing.T) {
	t.Parallel()
	report := runModScenario(t, "legacy")

	recorded, ok := report.owned()["run-1"]
	require.True(t, ok, "a separate-space wall is claimed as the run's worktree space")
	assert.Equal(t, "/repo/.good-vibes/worktrees/run-1", recorded.Folder)
	assert.Equal(t, "sp-wall", recorded.Space)
	assert.True(t, recorded.Claimed)
	assert.False(t, recorded.Closed)

	assert.Contains(t, commands(report), "space.rename")
	assert.Equal(t, "space.select", report.Calls[len(report.Calls)-1].Command)
	assert.Equal(t, "sp-wall", report.Calls[len(report.Calls)-1].Args["id"])
}

func TestModLegacyWallClosesAfterItsWorktreeGoes(t *testing.T) {
	t.Parallel()
	report := runModScenario(t, "legacy-gone")

	recorded := report.owned()["run-1"]
	assert.True(t, recorded.Closed)
	assert.Nil(t, recorded.Space, "a closed space is forgotten so it does not open again")
	assert.Contains(t, commands(report), "space.close")
}

func TestModLaneWorktreeStillOpensItsOwnSpace(t *testing.T) {
	t.Parallel()
	report := runModScenario(t, "lane")

	recorded, ok := report.owned()["run-1/p2"]
	require.True(t, ok)
	assert.Equal(t, "/repo/.good-vibes/worktrees/run-1-p2", recorded.Folder)
	assert.Contains(t, commands(report), "space.new")
}
