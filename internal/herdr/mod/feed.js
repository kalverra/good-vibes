// Finds the good-vibes project for the active space, or a pinned one, and
// reads its machine-readable status feed. The panel draws what this returns;
// the run files stay the binary's business.
import { exec, focused, panes, spaces, watchFolder } from "herdr";

// FEED_VERSION is the `status --json` schema this panel knows.
const FEED_VERSION = 6;

// BINARY is the good-vibes program. `good-vibes herdr setup` replaces it with
// the installing binary's absolute path, because the app's environment often
// lacks the shell's PATH.
const BINARY = "good-vibes"; // @good-vibes-binary

// WORKTREES marks a linked worktree good-vibes owns. Its git top is the
// worktree, not the project, so a space there maps back to its project.
const WORKTREES = "/.good-vibes/worktrees/";

/** The folder the active space is looking at: its focused terminal, else its
 *  active tab's first terminal, else the space folder. */
function currentFolder() {
  const space = (spaces() ?? []).find((candidate) => candidate.active);
  if (!space) return null;
  const tabs = new Set((space.tabs ?? []).map((tab) => tab.id));
  const terminals = (panes() ?? []).filter(
    (pane) => pane.terminal && pane.cwd && tabs.has(pane.tab),
  );
  const focusedPane = focused();
  const focusedTerminal = terminals.find((pane) => pane.pane === focusedPane?.pane);
  if (focusedTerminal) return focusedTerminal.cwd;
  const activeTab = (space.tabs ?? []).find((tab) => tab.active);
  return (
    terminals.find((pane) => pane.tab === activeTab?.id)?.cwd ?? space.folder ?? null
  );
}

/** The project the panel follows. A run worktree space maps back to the project
 *  that owns it; every other folder is left to git. */
function projectFolder() {
  const folder = currentFolder();
  if (!folder) return null;
  const normalized = folder.replace(/\\/g, "/");
  const marker = normalized.indexOf(WORKTREES);
  return marker >= 0 ? normalized.slice(0, marker) : folder;
}

/** The git top of a folder, or null when it has none. */
async function gitTop(folder) {
  try {
    const result = await exec("git", ["rev-parse", "--show-toplevel"], { cwd: folder });
    if (result.code !== 0) return null;
    const top = result.stdout.trim();
    return top || null;
  } catch {
    return null;
  }
}

/** The first useful line of a failed command's output. */
function firstLine(text) {
  return String(text ?? "").trim().split("\n")[0] || "";
}

/** Runs `good-vibes status --json` in a project. `status --json` succeeds in any
 *  git folder, so a failure is always real: it comes back as a document that
 *  carries `error` and `failed`, so the panel can say why and keep what it had. */
async function readProject(project) {
  const failed = (error) => ({ project, changes: [], error, failed: true });
  try {
    const result = await exec(BINARY, ["status", "--json"], { cwd: project });
    if (result.code !== 0) {
      const why = firstLine(result.stderr) || firstLine(result.stdout) || `exit ${result.code}`;
      return failed(`good-vibes status failed: ${why}`);
    }
    const document = JSON.parse(result.stdout);
    if (document?.version !== FEED_VERSION) {
      return failed(`feed version ${document?.version ?? "?"}; run good-vibes herdr setup`);
    }
    return {
      project: document.project || project,
      changes: Array.isArray(document.changes) ? document.changes : [],
      error: null,
    };
  } catch (e) {
    return failed(`good-vibes status failed: ${String(e?.message ?? e)}`);
  }
}

export class Feed {
  /** project pins the feed to one project, or null to follow the active space. */
  constructor(project = null) {
    // A board pins its project, so it reads the same feed in any space.
    this.pinned = project ? String(project) : null;
    this.documents = [];
    this.project = null;
    this.error = null;
    this.loading = false;
    this.again = false;
    this.watched = new Set();
    this.scope = null;
    this.scheduled = false;
  }

  /** Reads the feed's project once and starts watching its folders. */
  start(cx) {
    this.scope = null;
    this.refresh(cx);
  }

  /** Refreshes when the feed's project moves. */
  checkProjects(cx) {
    if (this.folder() === this.scope) return;
    this.refresh(cx);
  }

  /** The project this feed follows: the pinned one, else the active space's. */
  folder() {
    return this.pinned ?? projectFolder();
  }

  /** Reads the feed's project. Calls made while one is running queue one more. */
  refresh(cx) {
    if (this.loading) {
      this.again = true;
      return;
    }
    const scope = this.folder();
    this.scope = scope;
    this.loading = true;
    cx.spawn(async (cx) => {
      try {
        const project = scope ? await gitTop(scope) : null;
        this.project = project;
        const documents = [];
        if (project) {
          const document = await readProject(project);
          if (document.failed) {
            // Keep the last good read of this project, so one bad read does not
            // blank the panel; the error still shows in the footer.
            const last = this.documents.find((prior) => prior.project === project && !prior.failed);
            documents.push(last ? { ...last, error: document.error } : document);
          } else {
            documents.push(document);
          }
          this.watchProject(project, cx);
        }
        this.documents = documents;
        this.error = null;
      } catch (e) {
        this.error = String(e?.message ?? e);
      } finally {
        this.loading = false;
        cx.notify();
        if (this.again) {
          this.again = false;
          this.refresh(cx);
        }
      }
    });
  }

  /** Watches the folders that hold a project's changes and run state. */
  watchProject(project, cx) {
    for (const folder of [`${project}/.good-vibes`, `${project}/changes`]) {
      if (this.watched.has(folder)) continue;
      this.watched.add(folder);
      cx.spawn(async (cx) => {
        try {
          for (;;) {
            await watchFolder(folder);
            this.debounce(cx);
          }
        } catch {
          // A missing folder is fine; the 15 s timer tries again.
          this.watched.delete(folder);
        }
      });
    }
  }

  /** Refreshes at most once per burst of writes. */
  debounce(cx) {
    if (this.scheduled) return;
    this.scheduled = true;
    cx.timer.after(500, (cx) => {
      this.scheduled = false;
      this.refresh(cx);
    });
  }

  /** Every change from every project, with its project attached. */
  changes() {
    const rows = [];
    for (const document of this.documents) {
      for (const change of document.changes ?? []) {
        rows.push({ ...change, project: document.project, projectError: document.error });
      }
    }
    return rows;
  }
}
