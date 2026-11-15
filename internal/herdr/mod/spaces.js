// Worktree spaces: a running run's older wall opened its own space at the run
// worktree, nested under the repo, so Herdr showed the run's branch, diff, and
// files. Such a wall is the run's worktree space: the panel claims it in shared
// state and closes it once good-vibes removes the worktree. A newer wall shares
// the run terminal's own tab (`run_tab`) instead, so the panel owns no space for
// it and leaves the project space alone. Lane worktrees open from the Worktree
// button on their phase row, not automatically.
import { div } from "gpui-kit";
import { h_flex } from "gpui-base";
import { exec, panes, run, setShared, shared, spaces, theme } from "herdr";

// WORKTREE_SPACES is the shared record of the spaces this mod owns. Keys are a
// run id for a separate-space wall, or `<run id>/<team>` for a lane. Each value
// holds the folder and, once Herdr reports it, the space id. Recording before
// `space.new` keeps two copies of the mod from opening the same lane space,
// and keeping the record after a person closes the space keeps it closed.
const WORKTREE_SPACES = "good-vibes.worktree-spaces";

// CHECK_MS is how often a folder behind a live followed space is checked. A
// space outlives the worktree when good-vibes removes it, so the mod looks for
// that and closes the space.
const CHECK_MS = 5000;

// checking holds folders with a check in flight, so renders do not stack git
// processes.
const checking = new Set();

// slugs remembers each run's change slug from the last sync, so the Worktree
// buttons name a space the same way the automatic path does.
const slugs = new Map();

// checkedAt remembers when each folder was last answered, keyed by its path.
const checkedAt = new Map();

// pathKey makes two spellings of the same folder compare equal.
function pathKey(folder) {
  return String(folder ?? "")
    .replace(/\\/g, "/")
    .replace(/\/+$/, "");
}

// inside reports whether path is folder or below it.
function inside(path, folder) {
  const [at, dir] = [pathKey(path), pathKey(folder)];
  if (!at || !dir) return false;
  return at === dir || at.startsWith(`${dir}/`);
}

// spaceAt finds the space that shows a folder: a space with a live terminal in
// it, else a space whose own folder is that folder.
function spaceAt(folder) {
  const dir = pathKey(folder);
  if (!dir) return null;
  const all = spaces() ?? [];
  for (const pane of panes() ?? []) {
    if (!pane?.cwd || !inside(pane.cwd, dir)) continue;
    const space = all.find((candidate) =>
      (candidate.tabs ?? []).some((tab) => tab.id === pane.tab),
    );
    if (space) return space;
  }
  return all.find((candidate) => pathKey(candidate.folder) === dir) ?? null;
}

// records reads the shared record, dropping shapes this mod does not know.
function records() {
  const raw = shared(WORKTREE_SPACES);
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return {};
  const out = {};
  for (const [key, value] of Object.entries(raw)) {
    if (!value || typeof value !== "object") continue;
    if (!pathKey(value.folder)) continue;
    out[key] = {
      folder: String(value.folder),
      space: typeof value.space === "string" ? value.space : null,
      // claimed means the mod already matched its space to a folder, so a
      // space that takes the folder later is not one this mod opened.
      claimed: value.claimed === true,
      closed: value.closed === true,
    };
  }
  return out;
}

function save(next) {
  setShared(WORKTREE_SPACES, next);
  return next;
}

// remember records a space this mod is about to open, before it opens it.
// `space` stays null until Herdr reports the id.
function remember(key, folder) {
  const next = records();
  next[key] = { folder, space: null };
  save(next);
}

// claim fills in the space id Herdr made for a recorded folder.
function claim(next, all) {
  const known = new Set(all.map((space) => space.id));
  let changed = false;
  for (const entry of Object.values(next)) {
    if (entry.closed || entry.claimed) continue;
    if (entry.space && known.has(entry.space)) continue;
    const space = spaceAt(entry.folder);
    if (!space) continue;
    entry.space = space.id;
    entry.claimed = true;
    changed = true;
  }
  return changed;
}

// folderGone reports whether a worktree folder is no longer there. `exec`
// rejects when its folder is missing, which is what good-vibes leaves behind
// after it removes a worktree.
async function folderGone(folder) {
  try {
    const result = await exec("git", ["rev-parse", "--show-toplevel"], { cwd: folder });
    return result.code !== 0;
  } catch {
    return true;
  }
}

// checkGone closes the spaces this mod follows whose worktree has gone. A
// space the person already closed has nothing to do; its record stays so a
// lane space does not open again.
function checkGone(all) {
  const now = Date.now();
  for (const [key, entry] of Object.entries(records())) {
    if (!entry.space || !all.some((space) => space.id === entry.space)) continue;
    if (checking.has(entry.folder)) continue;
    if (now - (checkedAt.get(entry.folder) ?? 0) < CHECK_MS) continue;
    checkedAt.set(entry.folder, now);
    checking.add(entry.folder);
    folderGone(entry.folder)
      .then((gone) => {
        if (!gone) return;
        const current = records();
        const opened = current[key];
        if (!opened) return;
        if (opened.space) run("space.close", { id: opened.space, confirmed: true });
        // Keep the record so the space does not open again, but forget the
        // closed space.
        current[key] = { folder: opened.folder, space: null, closed: true };
        save(current);
        checkedAt.delete(entry.folder);
      })
      .catch(() => {
        // A failed check leaves the record for the next render.
      })
      .finally(() => checking.delete(entry.folder));
  }
}

// wallSpace returns the live worktree space a run's older wall opened, or null
// when the wall is gone or shares the run's own tab. A same-tab wall is never a
// space this mod owns: its space is the person's project space.
function wallSpace(entry, all = spaces() ?? []) {
  if (runTab(entry)) return null;
  const id = entry?.wall?.space;
  if (!id) return null;
  return all.find((space) => space.id === id) ?? null;
}

// runTab returns the recorded run tab for a wall that shares the run terminal's
// tab, or null for a separate-space wall or no wall.
function runTab(entry) {
  if (!entry?.wall?.run_tab) return null;
  return { space: entry.wall.space ?? null, tab: entry.wall.tab ?? null };
}

// syncSpaces claims a running run's older worktree space and closes claimed
// spaces whose worktree is gone. It runs on every panel render. The binary opens
// the wall; the panel never opens a space for a run, and a wall that shares the
// run's tab owns no space at all.
export function syncSpaces(feed) {
  if (!feed) return;
  const all = spaces() ?? [];
  const next = records();
  let changed = claim(next, all);

  for (const change of feed.changes()) {
    const entry = change?.run;
    if (!entry) continue;
    if (change.slug) slugs.set(entry.id, change.slug);
    if (entry.status !== "running" || !entry.worktree) continue;
    const wall = wallSpace(entry, all);
    if (!wall) continue;
    const recorded = next[entry.id];
    if (!recorded || recorded.space !== wall.id || !recorded.claimed || recorded.closed) {
      next[entry.id] = {
        folder: entry.worktree,
        space: wall.id,
        claimed: true,
        closed: false,
      };
      changed = true;
    }
    if (!wall.named) {
      run("space.rename", { id: wall.id, name: `gv ${change.slug ?? entry.id}` });
    }
  }

  if (changed) save(next);
  checkGone(all);
}

// openWorktree selects a worktree's space, or opens one and records it. The
// key keeps a run's worktree and each lane apart.
function openWorktree(folder, key, name) {
  const space = spaceAt(folder);
  if (space) {
    run("space.select", { id: space.id });
    return;
  }
  remember(key, folder);
  run("space.new", { name, folder });
}

// worktreeButton returns the run's main worktree control. A wall in the run's
// own tab selects the recorded space and tab without claiming either, so the
// person lands among the run's agents. An older separate-space wall is selected
// as before. A run with no wall keeps today's behavior. Lane worktrees live on
// their own phase rows through laneWorktreeButton.
export function worktreeButton(entry) {
  if (!entry?.worktree) return null;
  const t = theme();
  const slug = slugs.get(entry.id) ?? entry.id;
  return h_flex()
    .id("good-vibes-worktree")
    .flex_none()
    .items_center()
    .child(
      button(t, "Worktree", () => {
        const tab = runTab(entry);
        if (tab) {
          if (tab.space) run("space.select", { id: tab.space });
          if (tab.tab) run("tab.select", { id: tab.tab });
          return;
        }
        const wall = wallSpace(entry);
        if (wall) {
          run("space.select", { id: wall.id });
          return;
        }
        openWorktree(entry.worktree, entry.id, `gv ${slug}`);
      }),
    );
}

// laneWorktreeButton returns one lane's worktree control. A landed lane has no
// worktree, because landing removed it.
export function laneWorktreeButton(entry, lane) {
  if (!entry?.id || lane?.landed || !lane?.worktree) return null;
  const t = theme();
  const slug = slugs.get(entry.id) ?? entry.id;
  const team = lane.team || `p${lane.phase}`;
  return button(t, "Worktree", () =>
    openWorktree(lane.worktree, `${entry.id}/${team}`, `gv ${slug} ${team}`),
  );
}

function button(t, label, onClick) {
  return h_flex()
    .h(22)
    .flex_none()
    .px(8)
    .items_center()
    .rounded(5)
    .border_1()
    .border_color(t.border)
    .text_size(10)
    .text_color(t.muted)
    .cursor_pointer()
    .hover((s) => s.bg(t.hover).text_color(t.foreground))
    .on_click((_e, cx) => {
      cx.stop_propagation();
      onClick();
    })
    .child(div().child(label));
}
