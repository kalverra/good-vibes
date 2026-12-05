package herdr

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The panel's stop banner decides whether a run shows a saved blocker, which
// agent to open, and how to recover. These tests load panel.js under stubbed
// Herdr APIs and click the rendered buttons, so the policy is checked without
// a live app.

const panelStubHerdr = `export const state = {
  terminals: [],
  panes: [],
  agents: [],
  spaces: [],
  calls: [],
  notes: [],
  focused: null,
  theme: {
    background: "#000",
    foreground: "#fff",
    dim: "#888",
    muted: "#aaa",
    border: "#333",
    raised: "#111",
    blocked: "#f00",
    accent: "#0af",
    selected: "#123",
    hover: "#222",
    done: "#0f0",
    working: "#ff0",
    ansi1: "#f00",
    ansi2: "#0f0",
    ansi3: "#ff0",
    ansi4: "#00f",
    solid: "#0af",
    solid_foreground: "#000",
  },
};

export function terminals() {
  return state.terminals;
}

export function panes() {
  return state.panes;
}

export function agents() {
  return state.agents;
}

export function spaces() {
  return state.spaces;
}

export function focused() {
  return state.focused;
}

export function theme() {
  return state.theme;
}

export function run(command, args) {
  state.calls.push({ command, args: args ?? {} });
}

export async function hc() {
  return { code: 0, stdout: "", stderr: "" };
}

export function notify(note) {
  state.notes.push(note);
}

export async function exec() {
  return { code: 0, stdout: "", stderr: "" };
}

export async function watchFolder() {
  return new Promise(() => {});
}

export function shared() {
  return null;
}

export function setShared() {}

export function setAgentOrder() {}
`

const panelStubGPUI = `export class View {}

function element(kind) {
  const target = {
    kind,
    elementID: null,
    text: null,
    nodes: [],
    click: null,
    truncated: false,
  };
  const proxy = new Proxy(target, {
    get(t, prop) {
      if (prop === "__el") return t;
      if (prop in t) return t[prop];
      if (prop === "child") {
        return (child) => {
          if (child && typeof child === "object" && child.__el) t.nodes.push(child.__el);
          else if (child != null) t.text = String(child);
          return proxy;
        };
      }
      if (prop === "children") {
        return (items) => {
          for (const child of items ?? []) {
            if (child && typeof child === "object" && child.__el) t.nodes.push(child.__el);
          }
          return proxy;
        };
      }
      if (prop === "when") {
        return (condition, fn) => {
          if (condition) fn(proxy);
          return proxy;
        };
      }
      if (prop === "on_click") {
        return (fn) => {
          t.click = fn;
          return proxy;
        };
      }
      if (prop === "truncate") {
        return () => {
          t.truncated = true;
          return proxy;
        };
      }
      return (...args) => {
        if (prop === "id") t.elementID = String(args[0]);
        return proxy;
      };
    },
  });
  return proxy;
}

export function div() {
  return element("div");
}

export function svg() {
  return element("svg");
}
`

const panelStubBase = `import { div } from "gpui-kit";

export function h_flex() {
  return div();
}

export function v_flex() {
  return div();
}
`

const panelDriver = `import { state } from "herdr";
import Panel from "./panel.js";

const scenario = process.argv[2];
const panel = Object.create(Panel.prototype);
const t = state.theme;
const question =
  "Should the new check include generated files, or should it skip them the way the existing lint gate does?";
const remedy = "Answer in the agent, then resume the run.";

function run(overrides) {
  return Object.assign(
    {
      id: "run-1",
      project: "/repo",
      status: "stopped",
      stop_reason: "worker is still working",
      pending: "",
      blocker: null,
      phase: 2,
      task: 3,
      lanes: [],
      roles: [],
      resume: "good-vibes implement a-change --run run-1",
      terminal: null,
    },
    overrides,
  );
}

function change(run) {
  return { slug: "a-change", project: "/repo", status: "implementing", run };
}

function blocker(overrides) {
  return Object.assign(
    {
      role: "worker",
      agent: "",
      question,
      remedy,
      lane: 0,
      phase: 2,
      task: 3,
    },
    overrides,
  );
}

function find(node, pred) {
  if (pred(node)) return node;
  for (const child of node.nodes) {
    const found = find(child, pred);
    if (found) return found;
  }
  return null;
}

function click(root, id) {
  const node = find(root, (candidate) => candidate.elementID === id);
  if (!node) throw new Error("no element " + id);
  if (!node.click) throw new Error("element " + id + " has no click");
  node.click({}, { stop_propagation() {}, notify() {} });
}

function texts(node, out = []) {
  if (node.text != null) {
    out.push({ text: node.text, truncated: node.truncated, id: node.elementID });
  }
  for (const child of node.nodes) texts(child, out);
  return out;
}

function report(root) {
  return { calls: state.calls, texts: texts(root.__el), notes: state.notes };
}

let root;
if (scenario === "blocker") {
  const saved = blocker({
    role: "reviewer-2-p1",
    agent: "a-change-reviewer-2-phase1",
    lane: 1,
  });
  const selected = run({
    blocker: saved,
    lanes: [{ number: 1, team: "p1", phase: 2, task: 3, blocker: saved }],
    roles: [{ role: "reviewer-2", team: "p1", harness: "claude" }],
  });
  state.terminals = [
    {
      address: "t42",
      name: "a-change-reviewer-2-phase1",
      labels: { "gv.run": "run-1", "gv.role": "reviewer-2", "gv.team": "p1" },
    },
  ];
  state.panes = [{ pane: "p2", terminal: "t42" }];
  root = panel.stopBanner(t, change(selected), selected, []);
  click(root, "good-vibes-open-reviewer-2-p1");
  click(root, "good-vibes-resume-a-change");
} else if (scenario === "lane-blocker") {
  const saved = blocker({
    role: "reviewer-1-p2",
    agent: "a-change-reviewer-1-phase2",
    lane: 1,
    phase: 2,
    task: 4,
  });
  const selected = run({
    lanes: [{ number: 1, team: "p2", phase: 2, task: 4, blocker: saved }],
    roles: [{ role: "reviewer-1", team: "p2", harness: "claude" }],
  });
  state.terminals = [
    {
      address: "t43",
      name: "a-change-reviewer-1-phase2",
      labels: { "gv.run": "run-1", "gv.role": "reviewer-1", "gv.team": "p2" },
    },
  ];
  state.panes = [];
  root = panel.stopBanner(t, change(selected), selected, []);
  click(root, "good-vibes-open-reviewer-1-p2");
} else if (scenario === "legacy") {
  const selected = run({ stop_reason: "reviewer 1: the re-ask did not answer" });
  const terminal = { address: "t9", name: "a-change-reviewer-1-phase2" };
  state.terminals = [terminal];
  state.panes = [{ pane: "p9", terminal: "t9" }];
  root = panel.stopBanner(t, change(selected), selected, [
    { lane: null, role: { role: "reviewer-1", team: "" }, terminal },
  ]);
  click(root, "good-vibes-open-team-reviewer-1");
} else if (scenario === "no-agent") {
  const saved = blocker();
  const selected = run({ blocker: saved });
  root = panel.stopBanner(t, change(selected), selected, []);
  click(root, "good-vibes-resume-a-change");
} else if (scenario === "accept-findings") {
  const selected = run({
    status: "stopped",
    stop_reason:
      "max rounds (2) reached in the final gate with 2 open findings; run good-vibes implement a-change --run run-1 --accept-findings",
    accept_findings: "good-vibes implement a-change --run run-1 --accept-findings",
  });
  root = panel.stopBanner(t, change(selected), selected, []);
  click(root, "good-vibes-accept-a-change");
} else if (scenario === "hold") {
  const saved = blocker({
    role: "worker",
    agent: "a-change-worker-phase2",
    hold: {
      kind: "blocked",
      since: new Date(Date.now() - 120000).toISOString(),
      until: new Date(Date.now() + 3600000).toISOString(),
    },
  });
  const selected = run({ status: "running", stop_reason: "", blocker: saved });
  state.terminals = [
    {
      address: "t50",
      name: "a-change-worker-phase2",
      labels: { "gv.run": "run-1", "gv.role": "worker" },
    },
  ];
  state.panes = [{ pane: "p50", terminal: "t50" }];
  root = panel.stopBanner(t, change(selected), selected, []);
  const rows = [{ key: "/repo\u0000a-change", change: change(selected), project: "/repo" }];
  for (let poll = 0; poll < 2; poll++) panel.noteHolds(rows);
  click(root, "good-vibes-open-worker");
} else if (scenario === "hold-retry") {
  const selected = run({
    status: "running",
    stop_reason: "",
    blocker: null,
    hold: {
      kind: "retry",
      since: new Date(Date.now() - 60000).toISOString(),
      until: new Date(Date.now() + 3600000).toISOString(),
      try: 2,
      of: 3,
    },
  });
  root = panel.stopBanner(t, change(selected), selected, []);
  const rows = [{ key: "/repo\u0000a-change", change: change(selected), project: "/repo" }];
  for (let poll = 0; poll < 2; poll++) panel.noteHolds(rows);
} else if (scenario === "hold-owner") {
  const settling = blocker({
    role: "worker-p2",
    agent: "a-change-worker-p2",
    question: "Lane one question?",
    lane: 1,
  });
  const held = blocker({
    role: "reviewer-1-p3",
    agent: "a-change-reviewer-p3",
    question: "Lane two question?",
    lane: 2,
    phase: 3,
    task: 1,
    hold: {
      kind: "blocked",
      since: new Date(Date.now() - 60000).toISOString(),
      until: new Date(Date.now() + 3600000).toISOString(),
    },
  });
  const selected = run({
    status: "running",
    stop_reason: "",
    blocker: settling,
    hold: {
      kind: "blocked",
      since: held.hold.since,
      until: held.hold.until,
      lane: 2,
      role: "reviewer-1-p3",
    },
    lanes: [
      { number: 1, team: "p2", phase: 2, task: 2, blocker: settling },
      { number: 2, team: "p3", phase: 3, task: 1, blocker: held },
    ],
  });
  root = panel.stopBanner(t, change(selected), selected, []);
  const rows = [{ key: "/repo\u0000a-change", change: change(selected), project: "/repo" }];
  for (let poll = 0; poll < 2; poll++) panel.noteHolds(rows);
} else if (scenario === "hold-expired") {
  const saved = blocker({
    role: "worker",
    hold: {
      kind: "blocked",
      since: "2026-11-02T10:00:00Z",
      until: "2026-11-02T10:30:00Z",
    },
  });
  const selected = run({
    status: "running",
    stop_reason: "",
    blocker: saved,
    hold_expired: true,
  });
  root = panel.stopBanner(t, change(selected), selected, []);
  click(root, "good-vibes-resume-a-change");
} else if (scenario === "hold-retry-expired") {
  const selected = run({
    status: "running",
    stop_reason: "",
    blocker: null,
    hold: null,
    hold_expired: true,
  });
  root = panel.changeCard(t, { change: change(selected) });
  click(root, "good-vibes-resume-a-change");
} else if (scenario === "forecast") {
  const selected = run({
    status: "running",
    stop_reason: "",
    forecast: {
      base_branch: "main",
      base_tip: "dddd4444",
      conflicts: ["store.go", "store_test.go"],
      summary: "⚠ conflicts with main in 2 files: store.go, store_test.go",
    },
  });
  root = panel.changeCard(t, { change: change(selected) });
} else {
  console.error("unknown scenario " + scenario);
  process.exit(2);
}

console.log(JSON.stringify(report(root)));
`

// panelModule writes a throwaway node module root with stub Herdr packages and
// the panel's own files, then returns its path.
func panelModule(t *testing.T) string {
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
	stub("herdr", panelStubHerdr)
	stub("gpui-kit", panelStubGPUI)
	stub("gpui-base", panelStubBase)

	for _, name := range []string{"panel.js", "feed.js", "actions.js", "spaces.js"} {
		content, err := modContent.ReadFile("mod/" + name)
		require.NoError(t, err)
		write(name, string(content))
	}
	write("driver.mjs", panelDriver)
	return dir
}

type panelText struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
	ID        string `json:"id"`
}

type panelReport struct {
	Calls []modCall        `json:"calls"`
	Texts []panelText      `json:"texts"`
	Notes []map[string]any `json:"notes"`
}

// joined returns every text the banner drew, in draw order.
func (r panelReport) joined() string {
	parts := make([]string, 0, len(r.Texts))
	for _, text := range r.Texts {
		parts = append(parts, text.Text)
	}
	return strings.Join(parts, "\n")
}

// commandArgs returns the first call's args for one app command.
func (r panelReport) commandArgs(command string) map[string]any {
	for _, call := range r.Calls {
		if call.Command == command {
			return call.Args
		}
	}
	return nil
}

// runPanelScenario loads panel.js under stubs and returns the rendered text and
// app commands its stop banner produced.
func runPanelScenario(t *testing.T, scenario string) panelReport {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH; the panel's JavaScript policy needs it")
	}
	dir := panelModule(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, filepath.Join(dir, "driver.mjs"), scenario) //nolint:gosec // test harness
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "driver output: %s", out)
	var report panelReport
	require.NoError(t, json.Unmarshal(out, &report), string(out))
	return report
}

func TestModStopBannerReadsSavedBlocker(t *testing.T) {
	t.Parallel()
	report := runPanelScenario(t, "blocker")

	view := report.joined()
	assert.Contains(t, view, "Reviewer 2 needs you")
	assert.Contains(t, view, "Phase 2 · Task 3")
	assert.Contains(t, view, "Herdr agent a-change-reviewer-2-phase1")
	assert.Contains(t, view, "Question: Should the new check include generated files")
	assert.Contains(t, view, "Next: Answer in the agent, then resume the run.")
	assert.NotContains(t, view, "worker is still working", "a saved blocker outranks the stop reason")
	assert.NotContains(t, view, "Accept findings", "a blocker stop offers no accept remedy")

	for _, text := range report.Texts {
		if strings.Contains(text.Text, "Question: Should the new check") ||
			strings.Contains(text.Text, "Next: Answer in the agent") {
			assert.False(t, text.Truncated, "the question and remedy stay wrapped, not truncated")
		}
	}

	open := report.commandArgs("terminal.show")
	require.NotNil(t, open, "a native pane opens with terminal.show")
	assert.Equal(t, "t42", open["terminal"])

	opened := report.commandArgs("tab.new")
	require.NotNil(t, opened, "Resume keeps the existing idle-shell-or-new-tab behavior")
	assert.Equal(t, "gv a-change", opened["name"])
	assert.Equal(t, []any{"good-vibes", "implement", "a-change", "--run", "run-1"}, opened["argv"])
}

func TestModStopBannerReadsLaneBlockerAndPeeksSubAgent(t *testing.T) {
	t.Parallel()
	report := runPanelScenario(t, "lane-blocker")

	view := report.joined()
	assert.Contains(t, view, "Reviewer 1 needs you")
	assert.Contains(t, view, "Phase 2 · Task 4")
	assert.Contains(t, view, "Question: Should the new check include generated files")

	peek := report.commandArgs("terminal.peek")
	require.NotNil(t, peek, "a sub-agent without a pane peeks")
	assert.Equal(t, "t43", peek["terminal"])
	assert.Nil(t, report.commandArgs("terminal.show"))
}

func TestModStopBannerFallsBackToLiveAgent(t *testing.T) {
	t.Parallel()
	report := runPanelScenario(t, "legacy")

	view := report.joined()
	assert.Contains(t, view, "Reviewer 1 needs you")
	assert.Contains(t, view, "the re-ask did not answer")
	assert.NotContains(t, view, "Question:", "an older run keeps the stop-reason fallback")

	open := report.commandArgs("terminal.show")
	require.NotNil(t, open)
	assert.Equal(t, "t9", open["terminal"])
}

func TestModStopBannerOffersAcceptFindings(t *testing.T) {
	t.Parallel()
	report := runPanelScenario(t, "accept-findings")

	view := report.joined()
	assert.Contains(t, view, "Accept findings", "a spent final gate offers the accept remedy")
	assert.Contains(t, view, "Resume", "the accept remedy sits beside Resume")
	assert.Contains(t, view, "max rounds (2) reached in the final gate")

	opened := report.commandArgs("tab.new")
	require.NotNil(t, opened, "accepting findings runs the feed's command in a new tab")
	assert.Equal(t, "gv a-change", opened["name"])
	assert.Equal(t, []any{
		"good-vibes", "implement", "a-change", "--run", "run-1", "--accept-findings",
	}, opened["argv"])
}

func TestModRunCardShowsConflictForecast(t *testing.T) {
	t.Parallel()
	report := runPanelScenario(t, "forecast")

	view := report.joined()
	assert.Contains(t, view,
		"⚠ conflicts with main in 2 files: store.go, store_test.go")
}

func TestModStopBannerResumesWithoutAnAgent(t *testing.T) {
	t.Parallel()
	report := runPanelScenario(t, "no-agent")

	view := report.joined()
	assert.Contains(t, view, "Worker needs you")
	assert.Contains(t, view, "Question: Should the new check include generated files")
	assert.Contains(t, view, "Next: Answer in the agent, then resume the run.")
	assert.NotContains(t, view, "Open ", "a headless request has no agent to open")
	assert.Nil(t, report.commandArgs("terminal.show"))
	assert.Nil(t, report.commandArgs("terminal.peek"))

	opened := report.commandArgs("tab.new")
	require.NotNil(t, opened)
}

func TestModHoldBannerWaitsWithoutResume(t *testing.T) {
	t.Parallel()
	report := runPanelScenario(t, "hold")

	view := report.joined()
	assert.Contains(t, view, "Worker needs you · waiting")
	assert.Contains(t, view, "gives up at", "the banner names the hold deadline")
	assert.NotContains(t, view, "Resume", "a live hold continues by itself")

	open := report.commandArgs("terminal.show")
	require.NotNil(t, open, "the hold banner still opens the blocked agent")
	assert.Equal(t, "t50", open["terminal"])
	assert.Nil(t, report.commandArgs("tab.new"))

	require.Len(t, report.Notes, 1, "a repeated feed poll notifies once per hold")
	assert.Contains(t, report.Notes[0]["title"], "needs you")
	assert.Contains(t, report.Notes[0]["body"], "gives up at")
}

func TestModRetryHoldBannerWaitsWithoutResume(t *testing.T) {
	t.Parallel()
	report := runPanelScenario(t, "hold-retry")

	view := report.joined()
	assert.Contains(t, view, "transient failure · retry 2/3 at", "the banner words the retry hold")
	assert.NotContains(t, view, "Resume", "a live retry continues by itself")

	assert.Empty(t, report.Notes, "a retry is an automatic pause, not a block")
}

// TestModHoldUsesItsOwningLane pins that a run-level hold words and keys itself
// from its own lane and role, not from another lane's blocker.
func TestModHoldUsesItsOwningLane(t *testing.T) {
	t.Parallel()
	report := runPanelScenario(t, "hold-owner")

	view := report.joined()
	assert.Contains(t, view, "Reviewer 1 needs you · waiting", "the hold names its own role")
	assert.NotContains(t, view, "Worker needs you")
	require.Len(t, report.Notes, 1, "a repeated poll still notifies once")
	assert.Contains(t, report.Notes[0]["body"], "Reviewer 1 needs you")
}

func TestModHoldBannerResumesAfterDeadline(t *testing.T) {
	t.Parallel()
	report := runPanelScenario(t, "hold-expired")

	view := report.joined()
	assert.Contains(t, view, "Worker needs you")
	assert.NotContains(t, view, "waiting")
	assert.NotContains(t, view, "gives up at")

	opened := report.commandArgs("tab.new")
	require.NotNil(t, opened, "an expired hold reads as a stop and offers Resume")
	assert.Equal(t, []any{"good-vibes", "implement", "a-change", "--run", "run-1"}, opened["argv"])
}

func TestModExpiredRetryHoldShowsBannerAndResume(t *testing.T) {
	t.Parallel()
	report := runPanelScenario(t, "hold-retry-expired")

	view := report.joined()
	assert.Contains(t, view, "Run stopped", "a crashed retry hold reads as stopped")

	opened := report.commandArgs("tab.new")
	require.NotNil(t, opened, "a crashed retry hold offers Resume")
	assert.Equal(t, []any{"good-vibes", "implement", "a-change", "--run", "run-1"}, opened["argv"])
}
