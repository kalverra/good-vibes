// The Board view: one run's live progress, drawn from the pinned project's
// status feed. The phase pipeline strip shows folded segments, the Now Running
// stage spotlights the work in flight, and the checklist shows one phase's
// tasks in design order. The binary decides every state in the feed; this view
// only draws them.
import { View, div } from "gpui-kit";
import { h_flex, v_flex } from "gpui-base";
import { panes, props, run as runCommand, terminals, theme } from "herdr";
import { Feed } from "./feed.js";
import { resumeButton } from "./actions.js";
import { worktreeButton } from "./spaces.js";

// REFRESH_MS is the fallback read interval; the feed also watches the folders.
const REFRESH_MS = 15000;

export default class Board extends View {
  init(p, cx) {
    const pr = props() ?? p ?? {};
    const spec = pr.board ?? {};
    this.project = spec.project ? String(spec.project) : null;
    this.slug = spec.slug ? String(spec.slug) : "";
    this.runID = spec.run ? String(spec.run) : "";
    this.feed = new Feed(this.project);
    this.feed.start(cx);
    cx.timer.every(REFRESH_MS, (cx) => this.feed.refresh(cx));
    this.selected = null;
  }

  render(cx) {
    this.feed.checkProjects(cx);
    const t = theme();
    const change = this.change();
    const run = change && change.run?.id === this.runID ? change.run : null;
    return v_flex()
      .id("good-vibes-board")
      .size_full()
      .min_h(0)
      .bg(t.background)
      .text_color(t.foreground)
      .text_size(13)
      .when(Boolean(change), (el) => el.child(this.header(t, change, run)))
      .when(!change, (el) => el.child(this.plainHeader(t)))
      .child(
        v_flex()
          .id("good-vibes-board-scroll")
          .flex_1()
          .min_h(0)
          .p(10)
          .gap(10)
          .overflow_y_scrollbar()
          .when(!change, (el) => el.child(this.notice(t, this.missingChange())))
          .when(Boolean(change) && !run && Boolean(this.runID) && Boolean(change.run), (el) =>
            el.child(this.newerRun(t, change)),
          )
          .when(Boolean(change) && !run && (!this.runID || !change.run), (el) =>
            el.child(this.notice(t, this.missingRun(change))),
          )
          .when(Boolean(change) && Boolean(run), (el) =>
            el.children([
              this.pipeline(t, change, run),
              this.stage(t, change, run),
              this.checklist(t, change, run),
            ]),
          ),
      )
      .when(Boolean(this.problem()), (el) =>
        el.child(footer(t, this.problem(), t.ansi1)),
      );
  }

  /** The change this board was opened for, or null before the feed has it. */
  change() {
    const slug = this.slug;
    if (!slug) return null;
    return this.feed.changes().find((change) => change.slug === slug) ?? null;
  }

  /** The first read problem worth telling the person about. */
  problem() {
    if (this.feed.error) return this.feed.error;
    return this.feed.documents.find((document) => document.error)?.error ?? null;
  }

  missingChange() {
    if (this.feed.loading) return "Loading the change…";
    return `No change named ${this.slug || "—"} in this project.`;
  }

  missingRun(change) {
    const title = change?.title || change?.slug || this.slug;
    if (!this.runID) return `This board was opened without a run for ${title}.`;
    return `This board's run is no longer the newest run for ${title}.`;
  }

  /** A notice with a button that opens the board for the change's newer run. */
  newerRun(t, change) {
    return h_flex()
      .id(`good-vibes-board-newer-${change.slug}`)
      .p(8)
      .gap(8)
      .items_center()
      .flex_wrap()
      .rounded(6)
      .bg(t.selected)
      .border_1()
      .border_color(t.accent)
      .child(
        div()
          .flex_1()
          .min_w(0)
          .text_size(11.5)
          .text_color(t.foreground)
          .child(`${change.title || change.slug} has a newer run.`),
      )
      .child(
        actionButton(t, `good-vibes-board-newer-open-${change.slug}`, "Open board", t.accent, () =>
          openBoard(change),
        ),
      );
  }

  plainHeader(t) {
    return h_flex()
      .id("good-vibes-board-header")
      .h(42)
      .flex_none()
      .px(14)
      .gap(8)
      .items_center()
      .border_b(1)
      .border_color(t.border)
      .child(div().font_semibold().truncate().child(this.slug || "good-vibes board"));
  }

  /** Title, run status, phase position, and the run's time, tokens, and spend. */
  header(t, change, run) {
    const usage = run?.usage ?? {};
    const facts = [];
    if (run) {
      const time = activeTime(
        Number(usage.duration_seconds) || 0,
        Number(run.elapsed_seconds) || 0,
      );
      if (time) facts.push(time);
      const input = Number(usage.input_tokens) || 0;
      const output = Number(usage.output_tokens) || 0;
      if (input > 0 || output > 0) {
        facts.push(`${formatTokens(input)} in / ${formatTokens(output)} out`);
      }
      const cost = costOf(usage);
      if (cost != null) facts.push(`$${cost.toFixed(2)}`);
    }
    const position = run ? positionLabel(run) : "";
    const actions = [];
    if (run) {
      const log = logButton(t, run);
      if (log) actions.push(log);
      const resume = resumeButton(change, run);
      if (resume) actions.push(resume);
      const worktree = worktreeButton(run);
      if (worktree) actions.push(worktree);
    }
    return v_flex()
      .id("good-vibes-board-header")
      .flex_none()
      .px(12)
      .py(9)
      .gap(3)
      .border_b(1)
      .border_color(t.border)
      .child(
        h_flex()
          .gap(8)
          .items_center()
          .child(
            div()
              .flex_1()
              .min_w(0)
              .text_size(14)
              .font_semibold()
              .truncate()
              .child(change.title || change.slug),
          )
          .when(Boolean(run), (el) => el.child(runStatus(t, run)))
          .when(!run, (el) =>
            el.child(
              div()
                .flex_none()
                .text_size(10.5)
                .text_color(t.dim)
                .child(change.status || ""),
            ),
          ),
      )
      .child(
        h_flex()
          .gap(8)
          .items_center()
          .flex_wrap()
          .child(div().text_size(10.5).text_color(t.dim).child(change.slug))
          .when(Boolean(position), (el) =>
            el.child(
              div().text_size(10.5).text_color(t.muted).truncate().child(position),
            ),
          )
          .when(facts.length > 0, (el) =>
            el.child(div().text_size(10.5).text_color(t.dim).child(facts.join(" · "))),
          )
          .children(actions),
      );
  }

  /** The phase pipeline: folded done and queued segments, active phases, and
   *  the final gate. Clicking a phase or segment selects it for the checklist. */
  pipeline(t, change, run) {
    const phases = sortedPhases(change);
    const segments = change.segments ?? [];
    if (!segments.length) {
      return this.notice(t, "No phases in the design yet.");
    }
    const byNumber = new Map(phases.map((phase) => [phase.number, phase]));
    const selected = this.selection(change, run);
    const selectedNumber = selected?.number ?? null;
    const nodes = [];
    for (const segment of segments) {
      if (segment.state === "active") {
        for (let number = segment.first; number <= segment.last; number++) {
          const phase = byNumber.get(number);
          if (!phase) continue;
          nodes.push(this.phasePill(t, phase, selectedNumber));
        }
        continue;
      }
      nodes.push(this.segmentPill(t, segment, selectedNumber));
    }
    if (run.final) nodes.push(finalPill(t, run.final));
    return h_flex()
      .id("good-vibes-board-pipeline")
      .flex_none()
      .gap(4)
      .items_center()
      .flex_wrap()
      .children(
        nodes.flatMap((node, index) => (index ? [connector(t), node] : [node])),
      );
  }

  /** One active phase, as its own pill. */
  phasePill(t, phase, selectedNumber) {
    const name = cleanPhaseTitle(phase);
    const parts = [`Phase ${phase.number}${name ? `: ${name}` : ""}`];
    parts.push(`${phase.tasks_done}/${phase.tasks_total}`);
    const cost = costOf(phase.usage);
    if (cost != null) parts.push(`$${cost.toFixed(2)}`);
    return pipelinePill(t, {
      id: `good-vibes-board-phase-${phase.number}`,
      mark: "●",
      tone: t.working,
      label: parts.join(" · "),
      selected: phase.number === selectedNumber,
      onClick: (cx) => {
        this.selected = phase.number;
        cx.notify();
      },
    });
  }

  /** One folded run of done or queued phases. A click cycles its phases. */
  segmentPill(t, segment, selectedNumber) {
    const completed = segment.state === "done";
    const range =
      segment.first === segment.last
        ? `Phase ${segment.first}`
        : `Phases ${segment.first}–${segment.last}`;
    const numbers = [];
    for (let number = segment.first; number <= segment.last; number++) numbers.push(number);
    return pipelinePill(t, {
      id: `good-vibes-board-segment-${segment.first}-${segment.last}`,
      mark: completed ? "✓" : "○",
      tone: completed ? t.done : t.dim,
      label: `${range} · ${segment.tasks_done}/${segment.tasks_total}`,
      selected: numbers.includes(selectedNumber),
      onClick: (cx) => {
        const at = numbers.indexOf(this.selected);
        this.selected = numbers[(at + 1) % numbers.length];
        cx.notify();
      },
    });
  }

  /** The phase to inspect in the checklist. A click wins; otherwise the first
   *  active phase, else the last phase of a finished run, else the first. */
  selection(change, run) {
    const phases = sortedPhases(change);
    if (!phases.length) return null;
    const chosen = phases.find((phase) => phase.number === this.selected);
    if (chosen) return chosen;
    const active = phases.find((phase) => phase.state === "active");
    if (active) return active;
    if (run?.status === "done" || run?.final?.state === "done") {
      return phases[phases.length - 1];
    }
    return phases[0];
  }

  /** Full-width spotlight cards for the work in flight, or a compact bar. */
  stage(t, change, run) {
    const lanes = new Map((run.lanes ?? []).map((lane) => [lane.number, lane]));
    const cards = [];
    for (const phase of sortedPhases(change)) {
      for (const task of phase.tasks ?? []) {
        if (task.state !== "working" && task.state !== "review") continue;
        cards.push(this.taskStage(t, run, phase, task, lanes.get(task.lane)));
      }
      if (phase.activity) cards.push(this.activityStage(t, phase, phase.activity, run));
    }
    if (run.final && (run.final.state === "working" || run.final.state === "review")) {
      cards.push(this.finalStage(t, run, run.final));
    }
    return v_flex()
      .id("good-vibes-board-stage")
      .flex_none()
      .gap(5)
      .when(cards.length > 0, (el) =>
        el.child(div().text_size(10).font_medium().text_color(t.dim).child("Now Running")),
      )
      .child(
        cards.length
          ? h_flex()
              .gap(8)
              .items_start()
              .flex_wrap()
              .children(cards.map((card) => card.flex_1().min_w(220)))
          : this.idleStage(t, run),
      );
  }

  /** One active task's card, labeled with its lane or phase. */
  taskStage(t, run, phase, task, lane) {
    const review = task.state === "review";
    const blocked = Boolean(task.blocked);
    const name = cleanPhaseTitle(phase);
    const label = task.lane
      ? `Lane ${task.lane} · Phase ${phase.number}`
      : `Phase ${phase.number}${name ? `: ${name}` : ""}`;
    const verify = task.lane ? lane?.verify : run.verify;
    const usage = usageText(task.usage ?? lane?.usage);
    const agent = stageAgent(run, phase, review, lane);
    return v_flex()
      .id(`good-vibes-board-stage-task-${task.number}`)
      .p(10)
      .gap(5)
      .rounded(8)
      .bg(blocked ? t.blocked + "10" : t.raised)
      .border_1()
      .border_color(blocked ? t.blocked : t.border)
      .child(this.stageBadges(t, review, task.round, verify, label))
      .child(div().text_size(12.5).font_medium().child(task.text))
      .when(Boolean(usage), (el) =>
        el.child(div().text_size(10).text_color(t.dim).child(usage)),
      )
      .when(Boolean(agent) || blocked, (el) =>
        el.child(stageActions(t, agent, blocked)),
      );
  }

  /** Phase-level work such as a review, fix, handoff, or lane integration. */
  activityStage(t, phase, activity, run) {
    const review = activity.state === "review";
    const blocked = Boolean(activity.blocked);
    const usage = usageText(phase.usage, true);
    const agent = stageAgent(run, phase, review);
    return v_flex()
      .id(`good-vibes-board-stage-activity-${phase.number}`)
      .p(10)
      .gap(5)
      .rounded(8)
      .bg(blocked ? t.blocked + "10" : t.raised)
      .border_1()
      .border_color(blocked ? t.blocked : t.border)
      .child(
        this.stageBadges(
          t,
          review,
          activity.round,
          "",
          activity.kind === "integrate" ? "Parallel group" : `Phase ${phase.number}`,
        ),
      )
      .child(
        div().text_size(12.5).font_medium().child(activityText(phase, activity)),
      )
      .when(Boolean(usage), (el) =>
        el.child(div().text_size(10).text_color(t.dim).child(usage)),
      )
      .when(Boolean(agent) || blocked, (el) =>
        el.child(stageActions(t, agent, blocked)),
      );
  }

  /** The whole-change gate while it runs. */
  finalStage(t, run, gate) {
    const review = gate.state === "review";
    const pills = [];
    if (gate.stage) pills.push(pill(t, `stage ${gate.stage}`, t.muted));
    const verdict = gate.review ? reviewPill(t, gate.review) : null;
    if (verdict) pills.push(verdict);
    const usage = usageText(run.usage, true);
    const agent = stageAgent(run, null, review);
    return v_flex()
      .id("good-vibes-board-stage-final")
      .p(10)
      .gap(5)
      .rounded(8)
      .bg(t.raised)
      .border_1()
      .border_color(t.border)
      .child(this.stageBadges(t, review, 0, run.verify, "Final gate"))
      .child(div().text_size(12.5).font_medium().child(finalText(gate.stage)))
      .when(pills.length > 0, (el) =>
        el.child(h_flex().gap(4).items_center().flex_wrap().children(pills)),
      )
      .when(Boolean(usage), (el) =>
        el.child(div().text_size(10).text_color(t.dim).child(`Run · ${usage}`)),
      )
      .when(Boolean(agent), (el) => el.child(stageActions(t, agent, false)));
  }

  /** The badge, label, round, and verify line above a stage card's text. */
  stageBadges(t, review, round, verify, label) {
    return h_flex()
      .gap(5)
      .items_center()
      .flex_wrap()
      .child(stageBadge(t, review ? "Review" : "Working", review))
      .child(div().flex_1().min_w(0).text_size(9.5).text_color(t.dim).truncate().child(label))
      .when(round > 1, (el) => el.child(pill(t, `round ${round}`, t.muted)))
      .when(Boolean(verify), (el) => el.child(verifyPill(t, verify)));
  }

  /** A single compact bar when nothing is in flight. */
  idleStage(t, run) {
    const tone = runTone(t, run.status);
    return h_flex()
      .id("good-vibes-board-idle")
      .p(8)
      .gap(6)
      .items_center()
      .rounded(6)
      .bg(t.background)
      .child(div().size(6).rounded(3).bg(tone))
      .child(div().text_size(11).text_color(t.muted).child(idleText(run)));
  }

  /** The selected phase's heading and its tasks in design order. */
  checklist(t, change, run) {
    const phase = this.selection(change, run);
    if (!phase) return this.notice(t, "No phases in the design yet.");
    const lanes = new Map((run.lanes ?? []).map((lane) => [lane.number, lane]));
    const tasks = phase.tasks ?? [];
    return v_flex()
      .id("good-vibes-board-checklist")
      .flex_none()
      .gap(6)
      .child(this.phaseHeading(t, phase))
      .when(!tasks.length, (el) =>
        el.child(div().text_size(11).text_color(t.dim).child("No tasks in this phase.")),
      )
      .children(
        tasks.map((task) => this.taskRow(t, phase, task, lanes.get(task.lane))),
      );
  }

  /** Number, name, effort, verdict, and usage for the selected phase. */
  phaseHeading(t, phase) {
    const review = phase.review ? reviewPill(t, phase.review) : null;
    const usage = usageText(phase.usage, true);
    return h_flex()
      .id(`good-vibes-board-phase-heading-${phase.number}`)
      .gap(6)
      .items_center()
      .flex_wrap()
      .child(div().size(7).rounded(4).bg(phaseTone(t, phase.state)))
      .child(div().text_size(12).font_medium().child(phaseTitle(phase)))
      .when(Boolean(phase.effort), (el) =>
        el.child(
          effortChip(t, phase.effort, phase.effort_inherited, phase.effort_reason),
        ),
      )
      .child(
        div()
          .flex_none()
          .text_size(10)
          .text_color(t.muted)
          .child(`${phase.tasks_done}/${phase.tasks_total}`),
      )
      .when(Boolean(review), (el) => el.child(review))
      .when(Boolean(usage), (el) =>
        el.child(div().text_size(9.5).text_color(t.dim).child(usage)),
      );
  }

  /** One task: marker, number, text, its active badges, and its usage. */
  taskRow(t, phase, task, lane) {
    const blocked = Boolean(task.blocked);
    const usage = usageText(task.usage ?? lane?.usage);
    return h_flex()
      .id(`good-vibes-board-task-${task.number}`)
      .p(4)
      .gap(6)
      .items_start()
      .flex_wrap()
      .rounded(4)
      .bg(blocked ? t.blocked + "10" : t.raised)
      .when(blocked, (el) => el.border_1().border_color(t.blocked))
      .child(
        div()
          .flex_none()
          .w(14)
          .text_size(11)
          .text_color(taskTone(t, task.state))
          .child(taskMarker(task.state)),
      )
      .child(
        div()
          .flex_none()
          .w(20)
          .text_size(10)
          .text_color(t.dim)
          .text_right()
          .child(String(task.number)),
      )
      .child(
        div()
          .flex_1()
          .min_w(0)
          .text_size(11.5)
          .when(task.state === "done", (el) => el.text_color(t.muted))
          .child(task.text),
      )
      .when(task.lane > 0, (el) => el.child(pill(t, `lane ${task.lane}`, t.muted)))
      .when(task.round > 0, (el) => el.child(pill(t, `round ${task.round}`, t.muted)))
      .when(blocked, (el) => el.child(pill(t, "needs you", t.blocked)))
      .when(Boolean(usage), (el) =>
        el.child(div().flex_none().text_size(9.5).text_color(t.dim).child(usage)),
      );
  }

  notice(t, text) {
    return div().p(8).text_size(11.5).text_color(t.dim).child(text);
  }
}

/** Opens a run's board in a pane to the right. The panel uses this on demand. */
export function openBoard(change) {
  const run = change?.run;
  if (!run) return;
  runCommand("pane.split", {
    direction: "right",
    mod: "good-vibes",
    props: {
      board: {
        project: run.project || change.project,
        slug: change.slug,
        run: run.id,
      },
    },
  });
}

/** The panel's Board button, or null when the change has no run to show. */
export function boardButton(t, change) {
  if (!change?.run) return null;
  return h_flex()
    .id(`good-vibes-board-${change.slug}`)
    .h(24)
    .px(9)
    .flex_none()
    .items_center()
    .rounded(6)
    .border_1()
    .border_color(t.border)
    .bg(t.background)
    .text_color(t.foreground)
    .text_size(11)
    .font_medium()
    .cursor_pointer()
    .hover((style) => style.opacity(0.86))
    .on_click(() => openBoard(change))
    .child("Board");
}

/** The Log control: zoom the run's terminal pane, or focus the terminal when
 *  the app shows it without a pane. */
function logButton(t, run) {
  if (!run?.terminal) return null;
  return actionButton(t, "good-vibes-board-log", "Log", t.muted, () => {
    const pane = (panes() ?? []).find((candidate) => candidate.terminal === run.terminal);
    if (pane) {
      runCommand("pane.zoom", { pane: pane.pane });
      return;
    }
    runCommand("pane.focus", { terminal: run.terminal });
  });
}

/** Peek at the stage's live agent, and focus it when it waits on a person. */
function stageActions(t, agent, blocked) {
  return h_flex()
    .gap(4)
    .items_center()
    .flex_wrap()
    .when(Boolean(agent), (el) =>
      el.child(
        actionButton(t, `good-vibes-board-peek-${agent.address}`, "Peek", t.muted, () =>
          runCommand("terminal.peek", { terminal: agent.address }),
        ),
      ),
    )
    .when(blocked && Boolean(agent), (el) =>
      el.child(
        actionButton(t, `good-vibes-board-focus-${agent.address}`, "needs you", t.blocked, () =>
          runCommand("agent.focus", { terminal: agent.address }),
        ),
      ),
    )
    .when(blocked && !agent, (el) => el.child(pill(t, "needs you", t.blocked)));
}

/** The live sub-agent a stage card belongs to: the blocked one when there is
 *  one, else the worker for working work and a reviewer for review work. */
function stageAgent(run, phase, review, lane = null) {
  if (!run?.id) return null;
  const team = lane?.team ?? laneTeam(run, phase?.number);
  const live = (terminals() ?? []).filter((terminal) => terminal?.state !== "finished");
  const candidates = live.filter((terminal) => {
    const labels = terminal?.labels ?? {};
    if (labels["gv.run"] !== run.id) return false;
    return team ? labels["gv.team"] === team : !labels["gv.team"];
  });
  if (!candidates.length) return null;
  const blocked = candidates.find((terminal) => terminalStatus(terminal) === "blocked");
  if (blocked) return blocked;
  const roleMatch = candidates.find((terminal) => {
    const role = String(terminal?.labels?.["gv.role"] ?? "");
    const reviewer = role.includes("review");
    return review ? reviewer : !reviewer;
  });
  return roleMatch ?? candidates[0] ?? null;
}

/** The team marker for one phase's lane, or empty outside a parallel group. */
function laneTeam(run, number) {
  if (!number) return "";
  const lane = (run?.lanes ?? []).find((candidate) => candidate.phase === number);
  return lane?.team ?? "";
}

function terminalStatus(terminal) {
  if (!terminal) return null;
  const status = terminal.status ?? terminal.report?.state ?? terminal.report?.status;
  return typeof status === "string" ? status : (status?.state ?? null);
}

function actionButton(t, id, label, tone, onClick) {
  return h_flex()
    .id(id)
    .h(22)
    .flex_none()
    .px(8)
    .items_center()
    .rounded(5)
    .border_1()
    .border_color(t.border)
    .bg(t.background)
    .text_size(10)
    .text_color(tone)
    .cursor_pointer()
    .hover((style) => style.bg(t.hover).text_color(t.foreground))
    .on_click((_e, cx) => {
      cx.stop_propagation();
      onClick();
    })
    .child(div().child(label));
}

function pipelinePill(t, { id, mark, tone, label, selected, onClick }) {
  return h_flex()
    .id(id)
    .flex_none()
    .h(24)
    .px(8)
    .gap(5)
    .items_center()
    .rounded(6)
    .border_1()
    .border_color(selected ? t.accent : t.border)
    .bg(selected ? t.selected : t.background)
    .when(Boolean(onClick), (el) =>
      el.cursor_pointer().hover((style) => style.bg(t.hover)).on_click((_e, cx) => {
        cx.stop_propagation();
        onClick(cx);
      }),
    )
    .child(div().flex_none().text_size(10).text_color(tone).child(mark))
    .child(
      div()
        .max_w(280)
        .truncate()
        .text_size(10.5)
        .text_color(selected ? t.foreground : t.muted)
        .child(label),
    );
}

function finalPill(t, gate) {
  const state = gate.state || "queued";
  const mark = state === "done" ? "✓" : state === "queued" ? "○" : "●";
  const tone = taskTone(t, state);
  const label = `Final gate${gate.stage ? ` · ${gate.stage}` : ""}`;
  return pipelinePill(t, {
    id: "good-vibes-board-final",
    mark,
    tone,
    label,
    selected: false,
    onClick: null,
  });
}

function connector(t) {
  return div().flex_none().text_size(10).text_color(t.dim).child("→");
}

function stageBadge(t, label, review) {
  const tone = review ? t.accent : t.working;
  return h_flex()
    .flex_none()
    .h(18)
    .px(6)
    .gap(4)
    .items_center()
    .rounded(4)
    .bg(tone + "18")
    .child(div().size(5).rounded(3).bg(tone))
    .child(div().text_size(9.5).font_medium().text_color(tone).child(label));
}

function sortedPhases(change) {
  return [...(change.phases ?? [])].sort((a, b) => a.number - b.number);
}

function cleanPhaseTitle(phase) {
  return String(phase?.name ?? "")
    .trim()
    .replace(/^phase\s+\d+\s*[:—–-]\s*/i, "")
    .replace(/^phase\s+\d+\s*$/i, "")
    .trim();
}

function phaseTitle(phase) {
  const clean = cleanPhaseTitle(phase);
  return clean ? `Phase ${phase.number}: ${clean}` : `Phase ${phase.number}`;
}

function phaseTone(t, state) {
  if (state === "done") return t.done;
  if (state === "active") return t.working;
  return t.dim;
}

function taskTone(t, state) {
  switch (state) {
    case "done":
      return t.done;
    case "working":
      return t.working;
    case "review":
      return t.accent;
    default:
      return t.dim;
  }
}

function taskMarker(state) {
  switch (state) {
    case "done":
      return "✓";
    case "working":
      return "●";
    case "review":
      return "◎";
    default:
      return "○";
  }
}

function positionLabel(run) {
  if (run.final && (run.final.state === "working" || run.final.state === "review")) {
    return `Final gate${run.final.stage ? ` · ${run.final.stage}` : ""}`;
  }
  if (!run.phase) return "Not started";
  const name = cleanPhaseTitle({ name: run.phase_name });
  let label = `Phase ${run.phase}${name ? `: ${name}` : ""}`;
  if (run.task) label += ` · task ${run.task}`;
  return label;
}

function activityText(phase, activity) {
  const name = cleanPhaseTitle(phase);
  const label = `phase ${phase.number}${name ? `: ${name}` : ""}`;
  switch (activity.kind) {
    case "phase-review":
      return `Reviewing ${label}.`;
    case "phase-fix":
      return `Fixing ${label} after its review.`;
    case "handoff":
      return `Writing the handoff for ${label}.`;
    case "handoff-review":
      return `Reviewing the handoff for ${label}.`;
    case "integrate":
      return "Landing the parallel group's lanes.";
    default:
      return `Working on ${label}.`;
  }
}

function finalText(stage) {
  switch (stage) {
    case "verify":
      return "Checking the whole change.";
    case "fix":
      return "Fixing the final gate's findings.";
    case "review":
      return "Reviewing the whole change.";
    case "approved":
      return "The final gate passed.";
    default:
      return "The final gate is starting.";
  }
}

function idleText(run) {
  switch (run.status) {
    case "done":
      return "Run finished.";
    case "stopped":
    case "failed":
      return "Run stopped.";
    default:
      return run.phase > 0 ? "Waiting for the next turn." : "Run has not started yet.";
  }
}

function runStatus(t, run) {
  const tone = runTone(t, run.status);
  return h_flex()
    .flex_none()
    .gap(4)
    .items_center()
    .child(div().size(6).rounded(3).bg(tone))
    .child(div().text_size(10).text_color(tone).child(run.status || "unknown"));
}

function runTone(t, status) {
  switch (status) {
    case "running":
      return t.working;
    case "stopped":
    case "failed":
      return t.blocked;
    case "done":
      return t.done;
    default:
      return t.muted;
  }
}

function verifyPill(t, verify) {
  if (!verify) return null;
  return pill(t, `verify ${verify}`, /^failed/i.test(verify) ? t.blocked : t.done);
}

function reviewPill(t, review) {
  if (!review) return null;
  const label =
    `review ${review.verdict || "unreadable"}` +
    ` · ${plural(review.blockers, "blocker", "blockers")}` +
    ` · ${plural(review.nits, "nit", "nits")}`;
  return pill(t, label, reviewTone(t, review.verdict), () => {
    if (review.file) {
      runCommand("pane.split", {
        direction: "right",
        mod: "good-vibes",
        props: { file: review.file },
      });
    }
  });
}

function reviewTone(t, verdict) {
  if (/approv/i.test(verdict ?? "")) return t.done;
  if (/change|reject|fail/i.test(verdict ?? "")) return t.blocked;
  return t.muted;
}

function pill(t, label, tone, onClick) {
  return h_flex()
    .flex_none()
    .h(20)
    .px(6)
    .items_center()
    .rounded(4)
    .bg(t.background)
    .text_size(9.5)
    .text_color(tone)
    .when(Boolean(onClick), (el) =>
      el.cursor_pointer().hover((style) => style.bg(t.hover)).on_click((_e, cx) => {
        cx.stop_propagation();
        onClick(cx);
      }),
    )
    .child(div().child(label));
}

function effortChip(t, effort, inherited, reason) {
  const label = effortLabel(effort);
  if (!label) return null;
  const tone = inherited ? t.dim : effort === "hard" ? t.ansi3 : t.muted;
  return h_flex()
    .flex_none()
    .h(16)
    .px(4)
    .items_center()
    .rounded(3)
    .bg(t.background)
    .text_size(9)
    .text_color(tone)
    .when(Boolean(reason), (el) => el.tooltip(reason))
    .child(label);
}

function effortLabel(effort) {
  switch (String(effort ?? "").toLowerCase()) {
    case "easy":
      return "easy";
    case "medium":
      return "med";
    case "hard":
      return "hard";
    default:
      return String(effort ?? "");
  }
}

function usageText(usage, tokens) {
  if (!usage) return "";
  const parts = [];
  const duration = Number(usage.duration_seconds) || 0;
  if (duration > 0) parts.push(elapsed(duration));
  if (tokens) {
    const count = (Number(usage.input_tokens) || 0) + (Number(usage.output_tokens) || 0);
    if (count > 0) parts.push(`${formatTokens(count)} tok`);
  }
  const cost = costOf(usage);
  if (cost != null) parts.push(`$${cost.toFixed(2)}`);
  return parts.join(" · ");
}

function costOf(usage) {
  if (!usage) return null;
  const cost = Number(usage.cost_usd) || 0;
  if (usage.has_cost || cost > 0) return cost;
  return null;
}

// activeTime shows active duration, with wall-clock time beside it when a run
// sat paused long enough that the two differ.
function activeTime(activeSeconds, wallSeconds) {
  const active = Math.max(0, Number(activeSeconds) || 0);
  const wall = Math.max(0, Number(wallSeconds) || 0);
  if (!active) return wall > 0 ? `⏱ ${elapsed(wall)}` : "";
  if (wall > active + 60 && wall > active * 1.25) {
    return `⏱ ${elapsed(active)} active (${elapsed(wall)} wall)`;
  }
  return `⏱ ${elapsed(active)} active`;
}

function formatTokens(count) {
  const n = Math.max(0, Number(count) || 0);
  if (n < 1000) return String(n);
  if (n < 1_000_000) return `${rounded(n / 1000)}k`;
  return `${rounded(n / 1_000_000)}M`;
}

function rounded(value) {
  return String(Math.round(value * 10) / 10);
}

function elapsed(seconds) {
  const total = Math.max(0, Math.round(Number(seconds) || 0));
  if (total < 60) return `${total}s`;
  const minutes = Math.floor(total / 60);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  return `${hours}h ${minutes % 60}m`;
}

function plural(count, one, many) {
  const n = Number(count) || 0;
  return `${n} ${n === 1 ? one : many}`;
}

function footer(t, text, color) {
  return div()
    .flex_none()
    .px(12)
    .py(6)
    .border_t(1)
    .border_color(t.border)
    .text_size(11)
    .text_color(color)
    .child(text);
}
