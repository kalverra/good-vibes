// Run boards: a running run's board opens in a split beside the run's
// terminal, then fills the tab once. The panel opens one board per run id and
// records what it opened in shared state, so a board a person closes stays
// closed. A run with no terminal pane, such as one shown by a layout block,
// gets a board tab instead.
import { panes, run, setShared, shared } from "herdr";

// BOARDS is the shared record of the boards this mod opened. Keys are run ids.
// Each value holds the tab the board was split into, the good-vibes mod panes
// that tab already had, and the board pane, once Herdr reports it. The record
// stays after a person closes the board, so it does not open again for that
// run.
const BOARDS = "good-vibes.boards";

// records reads the shared record, dropping shapes this mod does not know.
function records() {
  const raw = shared(BOARDS);
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return {};
  const out = {};
  for (const [id, value] of Object.entries(raw)) {
    if (!value || typeof value !== "object") continue;
    out[id] = {
      project: typeof value.project === "string" ? value.project : "",
      tab: typeof value.tab === "string" ? value.tab : null,
      panes: Array.isArray(value.panes)
        ? value.panes.filter((pane) => typeof pane === "string")
        : [],
      board: typeof value.board === "string" ? value.board : null,
    };
  }
  return out;
}

function save(next) {
  setShared(BOARDS, next);
  return next;
}

// modPanes lists the good-vibes mod panes in a tab.
function modPanes(tab) {
  return (panes() ?? []).filter((pane) => pane.tab === tab && pane.mod === "good-vibes");
}

// boardProps is the prop shape the Board view reads: the run's project, the
// change slug, and the exact run id.
function boardProps(change) {
  const entry = change.run;
  return {
    board: {
      project: entry.project || change.project,
      slug: change.slug,
      run: entry.id,
    },
  };
}

// zoomPending finds the pane a recorded split made, remembers it, and zooms it
// once. The new pane is the good-vibes mod pane that appeared in the run's tab
// after the split, so a document opened there at the same moment is rare and
// harmless.
function zoomPending(next) {
  for (const entry of Object.values(next)) {
    if (!entry.tab || entry.board) continue;
    const opened = modPanes(entry.tab).find((pane) => !entry.panes.includes(pane.pane));
    if (!opened) continue;
    entry.board = opened.pane;
    save(next);
    run("pane.zoom", { pane: opened.pane });
  }
}

// prune drops runs that left a project the feed just read, so the record does
// not grow without bound. A failed read or a project this panel is not showing
// keeps its records, because its live set is incomplete.
function prune(next, feed) {
  const loaded = new Set();
  for (const document of feed.documents ?? []) {
    if (!document.failed) loaded.add(document.project);
  }
  if (!loaded.size) return false;
  const live = new Set();
  for (const change of feed.changes()) {
    if (change?.run?.id) live.add(change.run.id);
  }
  let changed = false;
  for (const [id, entry] of Object.entries(next)) {
    if (!loaded.has(entry.project)) continue;
    if (live.has(id)) continue;
    delete next[id];
    changed = true;
  }
  return changed;
}

// syncBoards opens a running run's board once, then zooms it. It runs on every
// panel render, beside syncSpaces.
export function syncBoards(feed) {
  if (!feed) return;
  const all = panes() ?? [];
  const next = records();
  zoomPending(next);

  for (const change of feed.changes()) {
    const entry = change?.run;
    if (!entry?.id || !entry.terminal) continue;
    if (entry.status !== "running") continue;
    if (next[entry.id]) continue;
    const props = boardProps(change);
    const project = String(change.project || entry.project || "");
    const terminalPane = all.find((pane) => pane.terminal === entry.terminal);
    if (terminalPane) {
      next[entry.id] = {
        project,
        tab: terminalPane.tab,
        panes: modPanes(terminalPane.tab).map((pane) => pane.pane),
        board: null,
      };
      // Record before asking Herdr, so another copy of the panel sees the run
      // as taken and does not split a second board.
      save(next);
      run("pane.split", {
        direction: "right",
        pane: terminalPane.pane,
        mod: "good-vibes",
        props,
      });
      continue;
    }
    // A run whose terminal has no pane, such as one a layout block shows, gets
    // a tab of its own.
    next[entry.id] = { project, tab: null, panes: [], board: null };
    save(next);
    run("tab.new", {
      name: `gv ${change.slug ?? entry.id} board`,
      mod: "good-vibes",
      props,
    });
  }

  if (prune(next, feed)) save(next);
}
