// The panel's action buttons. Run starts a designed change in its own tab;
// Resume continues a stopped run where its agents are, or in a new tab when
// the run terminal is gone or busy. Proposal, Design, and Handoff open in the
// document viewer, and the run's review pill opens its newest verdict the same
// way. A failed check's pill opens its log as plain text.
import { h_flex } from "gpui-base";
import { hc, notify, run as runCommand, terminals, theme } from "herdr";

/** The primary Run button for a designed change that has never run and waits on nothing. */
export function runButton(t, change, run) {
  if (!canRun(change, run)) return null;
  return button(t, `good-vibes-run-${change.slug}`, "Run", true, () => {
    openTab(change, runArgv(change.slug));
  });
}

/** The Resume button for a stopped run, or null when there is nothing to resume. */
export function resumeButton(change, run) {
  if (!canResume(run)) return null;
  const t = theme();
  return button(t, `good-vibes-resume-${change.slug}`, "Resume", false, (_e, cx) =>
    sendRunCommand(change, run, run.resume, cx),
  );
}

/** The Accept findings button for a spent final gate, or null otherwise. */
export function acceptFindingsButton(change, run) {
  const command = String(run?.accept_findings ?? "").trim();
  if (!command) return null;
  const t = theme();
  return button(t, `good-vibes-accept-${change.slug}`, "Accept findings", false, (_e, cx) =>
    sendRunCommand(change, run, command, cx),
  );
}

/** Proposal, Design, and Handoff belong on the change header, not the run card. */
export function changeDocumentButtons(t, change) {
  const buttons = [];
  const files = change.files ?? {};
  if (files.design && DESIGNED.has(change.status)) {
    buttons.push(documentButton(t, change, "design", "Design", files.design));
  }
  if (files.handoff) {
    buttons.push(documentButton(t, change, "handoff", "Handoff", files.handoff));
  }
  if (files.proposal) {
    buttons.push(documentButton(t, change, "proposal", "Proposal", files.proposal));
  }
  return buttons;
}

/** The click handler that opens a run's newest review, or null. */
export function reviewDocument(change, run) {
  if (!run?.review?.file) return null;
  return () => openDocument(run.review.file);
}

/** The click handler that opens the newest whole-change final verdict, or null. */
export function finalReviewDocument(change) {
  const file = change?.run?.final?.review?.file;
  return file ? () => openDocument(file) : null;
}

/** The click handler that opens a failed check's log as plain text, or null. */
export function checkLogDocument(check) {
  if (check?.state !== "failed" || !check.log) return null;
  return () => openDocument(check.log, { plain: true });
}

// canRun reports whether the change is designed, has never run, and waits on
// no unfinished change. implement would refuse a waiting change anyway.
function canRun(change, run) {
  return !run && change.status === "designed" && !change.waiting && Boolean(change.project);
}

// canResume reports whether the run stopped before finishing, or a saved hold
// outlived its deadline. A live hold still owns its agents, and a done run has
// nothing left to continue. The feed resolves expiry from the raw cursor holds,
// so a retry with no blocker still offers Resume after a crash.
function canResume(run) {
  if (!run) return false;
  if (run.status === "stopped" || run.status === "failed") return true;
  return run.status === "running" && Boolean(run.hold_expired);
}

// resume sends the continued run into its own shell when it is idle there, so
// the resumed process finds the agents that shell started. Otherwise it opens
// a tab, which also gives the run a fresh home for new agents.
function resume(change, run, cx) {
  sendRunCommand(change, run, run.resume, cx);
}

// sendRunCommand types a saved feed command into the run's own idle shell, or
// opens a tab that runs it. The feed owns the exact command, so the panel never
// builds a run command itself.
function sendRunCommand(change, run, saved, cx) {
  const terminal = idleShell(run);
  if (!terminal) {
    openTab(change, commandArgv(change, run, saved));
    return;
  }
  const command = String(saved ?? "").trim() || commandArgv(change, run, saved).join(" ");
  cx.spawn(async () => {
    // hc send pastes the text and submits it with Enter itself.
    const result = await hc(["send", terminal.address, command]).catch((e) => ({
      code: 1,
      stderr: String(e?.message ?? e),
    }));
    if (result.code !== 0) {
      notify({
        title: `Cannot run ${change.slug}`,
        body: (result.stderr || "").trim() || "hc send failed",
        level: "error",
      });
    }
  });
}

// idleShell finds the run's own terminal when it is live, sitting at a shell
// prompt, and not hosting an agent. Exactly then is it safe to type into it.
function idleShell(run) {
  if (!run?.terminal) return null;
  const terminal = (terminals() ?? []).find((it) => it?.address === run.terminal);
  if (!terminal || terminal.state === "finished") return null;
  const program = terminal.program ?? {};
  if (!program.shell || program.agent) return null;
  const status = terminal.status ?? terminal.report?.state ?? terminal.report?.status;
  const word = typeof status === "string" ? status : (status?.state ?? null);
  // A shell reports no status; an agent's stale "done" is not a prompt either.
  return !word || word === "idle" ? terminal : null;
}

// openTab starts a run in a tab named for the change. The shell stays after
// the process exits, which is what lets a later Resume find its agents.
function openTab(change, argv) {
  runCommand("tab.new", {
    name: `gv ${change.slug}`,
    folder: change.project,
    argv,
  });
}

// DESIGNED lists the statuses that have a design.md on disk.
const DESIGNED = new Set(["designed", "implementing", "done"]);

function documentButton(t, change, kind, label, file) {
  return button(t, `good-vibes-${kind}-${change.slug}`, label, false, () => {
    openDocument(file);
  });
}

function openDocument(file, extra = {}) {
  runCommand("pane.split", {
    direction: "right",
    mod: "good-vibes",
    props: { file, ...extra },
  });
}

// runArgv is the command for a change that has never run.
function runArgv(slug) {
  return ["good-vibes", "implement", slug];
}

// resumeArgv splits the feed's exact resume command so the tab runs the same
// command the CLI prints. A saved command of another kind splits the same way,
// and the fallback covers an older feed that omits the field. The feed's slugs
// and run ids never hold spaces.
function commandArgv(change, run, saved) {
  const command = String(saved ?? "").trim();
  if (command) return command.split(/\s+/);
  return ["good-vibes", "implement", change.slug, "--run", run.id];
}

function button(t, id, label, primary, onClick) {
  return h_flex()
    .id(id)
    .h(24)
    .px(9)
    .flex_none()
    .items_center()
    .rounded(6)
    .border_1()
    .border_color(primary ? t.solid : t.border)
    .bg(primary ? t.solid : t.background)
    .text_color(primary ? t.solid_foreground : t.foreground)
    .text_size(11)
    .font_medium()
    .cursor_pointer()
    .hover((s) => s.opacity(0.86))
    .on_click(onClick)
    .child(label);
}
