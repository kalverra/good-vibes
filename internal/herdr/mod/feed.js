// Finds good-vibes projects and reads their machine-readable status feed.
// The panel draws what this returns; the run files stay the binary's business.
import { exec, spaces, terminals, watchFolder } from "herdr";

// FEED_VERSION is the `status --json` schema this panel knows.
const FEED_VERSION = 1;

// WORKTREES marks a linked worktree good-vibes owns. Its git top is the
// worktree, not the project, so a space there does not name a project.
const WORKTREES = "/.good-vibes/worktrees/";

/** Projects that live terminals label with gv.project. */
function labeledProjects() {
  const found = new Set();
  for (const terminal of terminals() ?? []) {
    const project = terminal?.labels?.["gv.project"];
    if (project) found.add(project);
  }
  return found;
}

/** Whether a folder is a run worktree, whose project is somewhere else. */
function isWorktree(folder) {
  return folder.replace(/\\/g, "/").includes(WORKTREES);
}

/** The git top of a local space folder, or null when it has none. */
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

/** Every project to ask: labelled by a live run, or the git top of a local
 *  space that is not one of our run worktrees. */
async function discoverProjects() {
  const found = labeledProjects();
  const visits = [];
  for (const space of spaces() ?? []) {
    if (space.machine) continue;
    const folder = space.folder;
    if (!folder || isWorktree(folder)) continue;
    visits.push(gitTop(folder));
  }
  for (const top of await Promise.all(visits)) {
    if (top) found.add(top);
  }
  return [...found].sort();
}

/** Runs `good-vibes status --json` in a project. A folder that is not a
 *  good-vibes project is skipped; a feed from a newer binary is an error. */
async function readProject(project) {
  try {
    const result = await exec("good-vibes", ["status", "--json"], { cwd: project });
    if (result.code !== 0) return null;
    const document = JSON.parse(result.stdout);
    if (document?.version !== FEED_VERSION) {
      return {
        project,
        changes: [],
        error: `feed version ${document?.version ?? "?"}; run good-vibes herdr setup`,
      };
    }
    return {
      project: document.project || project,
      changes: Array.isArray(document.changes) ? document.changes : [],
      error: null,
    };
  } catch {
    return null;
  }
}

export class Feed {
  constructor() {
    this.documents = [];
    this.error = null;
    this.loading = false;
    this.again = false;
    this.watched = new Set();
    this.labeled = "";
    this.scheduled = false;
  }

  /** Reads every project once and starts watching their folders. */
  start(cx) {
    this.labeled = [...labeledProjects()].sort().join("\n");
    this.refresh(cx);
  }

  /** Refreshes when the set of labelled live projects changes. */
  checkProjects(cx) {
    const next = [...labeledProjects()].sort().join("\n");
    if (next === this.labeled) return;
    this.labeled = next;
    this.refresh(cx);
  }

  /** Reads every project. Calls made while one is running queue one more. */
  refresh(cx) {
    if (this.loading) {
      this.again = true;
      return;
    }
    this.loading = true;
    cx.spawn(async (cx) => {
      try {
        const projects = await discoverProjects();
        const documents = [];
        for (const project of projects) {
          const document = await readProject(project);
          if (document) documents.push(document);
        }
        this.documents = documents;
        this.error = null;
        for (const project of projects) this.watchProject(project, cx);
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
