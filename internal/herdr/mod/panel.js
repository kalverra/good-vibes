// The good-vibes panel: the project's active changes, and the selected
// change's plan and latest run. It draws only what `status --json` and Herdr
// report.
import { View, div } from "gpui-kit";
import { h_flex, v_flex } from "gpui-base";
import {
  agents,
  focused,
  panes,
  run as runCommand,
  setAgentOrder,
  terminals,
  theme,
} from "herdr";
import { Feed } from "./feed.js";
import {
  changeDocumentButtons,
  resumeButton,
  reviewDocument,
  runButton,
} from "./actions.js";
import { laneWorktreeButton, worktreeButton } from "./spaces.js";

const REFRESH_MS = 15000;

export default class Panel extends View {
  init(pr, cx) {
    this.pane = pr?.pane ?? null;
    this.feed = new Feed();
    this.feed.start(cx);
    cx.timer.every(REFRESH_MS, (cx) => this.feed.refresh(cx));
    this.selected = null;
    this.expandedDonePhases = false;
    this.expandedQueuedPhases = false;
    this.expandedQueuedLanes = false;
  }

  render(cx) {
    this.feed.checkProjects(cx);
    const t = theme();
    const rows = this.rows();
    const selected = rows.find((row) => row.key === this.selected) ?? rows[0] ?? null;
    if (selected) this.selected = selected.key;
    return v_flex()
      .id("good-vibes")
      .size_full()
      .min_h(0)
      .bg(t.background)
      .text_color(t.foreground)
      .text_size(13)
      .child(this.header(t, rows.length))
      .child(
        v_flex()
          .id("good-vibes-scroll")
          .flex_1()
          .min_h(0)
          .p(8)
          .gap(8)
          .overflow_y_scrollbar()
          .when(rows.length > 1, (el) => el.child(this.switcher(t, rows)))
          .when(Boolean(selected), (el) => el.child(this.changeCard(t, selected)))
          .when(!selected, (el) => el.child(this.empty(t))),
      )
      .when(Boolean(this.problem()), (el) =>
        el.child(footer(t, this.problem(), t.ansi1)),
      );
  }

  /** The first problem worth telling the person about. */
  problem() {
    if (this.feed.error) return this.feed.error;
    return this.feed.documents.find((document) => document.error)?.error ?? null;
  }

  /** One row per active change, with its project attached. */
  rows() {
    return this.feed.changes().map((change) => ({
      key: `${change.project}\u0000${change.slug}`,
      change,
      project: change.project,
    }));
  }

  header(t, count) {
    const project = this.feed.project;
    const name = project ? projectName(project) : null;
    const summary = this.feed.loading
      ? "refreshing…"
      : name
        ? `${count} change${count === 1 ? "" : "s"}`
        : "no project in this space";
    return h_flex()
      .id("good-vibes-header")
      .h(42)
      .flex_none()
      .px(14)
      .gap(8)
      .items_center()
      .border_b(1)
      .border_color(t.border)
      .child(div().font_semibold().child(name ?? "good-vibes"))
      .child(div().text_size(11).text_color(t.dim).child(summary));
  }

  /** A compact selector bar, shown only when more than one change exists. */
  switcher(t, rows) {
    return h_flex()
      .id("good-vibes-switcher")
      .flex_none()
      .gap(4)
      .items_center()
      .flex_wrap()
      .children(rows.map((row, index) => this.switcherChip(t, row, index)));
  }

  switcherChip(t, { key, change }, index) {
    const run = change.run;
    const selected = key === this.selected;
    return h_flex()
      .id(`good-vibes-switch-${index}`)
      .flex_none()
      .h(24)
      .px(8)
      .gap(5)
      .items_center()
      .rounded(5)
      .border_1()
      .border_color(selected ? t.accent : t.border)
      .bg(selected ? t.selected : t.background)
      .cursor_pointer()
      .when(!selected, (el) => el.hover((s) => s.bg(t.hover)))
      .on_click((_e, cx) => {
        this.selected = key;
        cx.notify();
      })
      .child(div().text_size(10.5).font_medium().truncate().child(change.slug))
      .when(Boolean(run), (el) => el.child(runStatus(t, run)));
  }

  empty(t) {
    return div()
      .p(8)
      .text_size(12)
      .text_color(t.dim)
      .child(this.feed.loading ? "Loading changes…" : "No active changes");
  }

  /** One unified card for the selected change and its run. */
  changeCard(t, { change }) {
    const run = change.run;
    const live = liveTerminals();
    const pinned = pinnedAgents();
    const blocked = run ? blockedAgents(run, live) : [];
    const phases = change.phases ?? [];
    const done = Number(change.tasks_done) || 0;
    const total = Number(change.tasks_total) || 0;
    const lineup = run ? lineupSummary(run) : "";
    const lanes = run?.lanes ?? [];
    return v_flex()
      .id("good-vibes-card")
      .flex_none()
      .p(10)
      .gap(8)
      .rounded(8)
      .border_1()
      .border_color(t.border)
      .bg(t.raised)
      .child(this.changeHeader(t, change, run, done, total))
      .when(Boolean(run) && shouldStopBanner(run, blocked), (el) =>
        el.child(this.stopBanner(t, change, run, blocked)),
      )
      .when(Boolean(run), (el) => el.child(this.telemetryStrip(t, change, run)))
      .when(Boolean(lineup), (el) =>
        el.child(
          div()
            .id("good-vibes-lineup")
            .flex_none()
            .text_size(9.5)
            .text_color(t.dim)
            .truncate()
            .child(lineup),
        ),
      )
      .when(Boolean(change.error), (el) =>
        el.child(div().text_size(10.5).text_color(t.ansi1).truncate().child(change.error)),
      )
      .when(!phases.length, (el) =>
        el.child(div().text_size(11).text_color(t.dim).child("No phases in the design yet.")),
      )
      .children(this.phasePlan(t, change))
      .when(Boolean(run) && lanes.length > 0, (el) =>
        el.children(this.laneRows(t, run, live, pinned)),
      )
      .when(Boolean(run) && lanes.length === 0 && (run.roles ?? []).length > 0, (el) =>
        el.children(this.sequentialTeam(t, run, live, pinned)),
      );
  }

  /** The change title, identity, actions, and segmented phase progress. */
  changeHeader(t, change, run, done, total) {
    const actions = changeDocumentButtons(t, change);
    const start = runButton(t, change, run);
    if (start) actions.push(start);
    const resume = resumeButton(change, run);
    if (resume) actions.push(resume);
    return v_flex()
      .id("good-vibes-change-header")
      .flex_none()
      .gap(5)
      .child(
        h_flex()
          .items_center()
          .justify_between()
          .gap(6)
          .child(
            div()
              .flex_1()
              .min_w(0)
              .font_semibold()
              .truncate()
              .child(change.title || change.slug),
          )
          .child(lifecyclePill(t, change)),
      )
      .child(
        h_flex()
          .items_center()
          .gap(6)
          .flex_wrap()
          .child(
            h_flex()
              .flex_1()
              .min_w(0)
              .gap(5)
              .items_center()
              .child(div().text_size(10.5).text_color(t.dim).truncate().child(change.slug))
              .when(Boolean(run), (el) => el.child(runStatus(t, run))),
          )
          .when(actions.length > 0, (el) =>
            el.child(h_flex().gap(4).items_center().flex_wrap().children(actions)),
          ),
      )
      .child(
        h_flex()
          .gap(7)
          .items_center()
          .child(segmentedProgress(t, change, done, total))
          .child(
            div()
              .flex_none()
              .text_size(10.5)
              .text_color(t.dim)
              .child(total ? `${done}/${total}` : "no tasks"),
          ),
      );
  }

  /** Run-wide active time, tokens, spend, branch, and the worktree control. */
  telemetryStrip(t, change, run) {
    const usage = run.usage ?? {};
    const active = Number(usage.duration_seconds) || 0;
    const wall = Number(run.elapsed_seconds) || 0;
    const parts = [];
    const time = activeTime(active, wall);
    if (time) parts.push(time);
    const input = Number(usage.input_tokens) || 0;
    const output = Number(usage.output_tokens) || 0;
    if (input > 0 || output > 0) {
      parts.push(`${formatTokens(input)} in / ${formatTokens(output)} out`);
    }
    const cost = runCostValue(run);
    if (cost != null) parts.push(`$${cost.toFixed(2)}`);
    if (run.branch) parts.push(run.branch);
    const tree = worktreeButton(run);
    return v_flex()
      .id("good-vibes-telemetry")
      .flex_none()
      .gap(4)
      .when(parts.length > 0 || Boolean(tree), (el) =>
        el.child(
          h_flex()
            .gap(8)
            .items_center()
            .justify_between()
            .child(
              div()
                .flex_1()
                .min_w(0)
                .text_size(10.5)
                .text_color(t.dim)
                .truncate()
                .child(parts.join(" · ")),
            )
            .when(Boolean(tree), (child) => child.child(tree)),
        ),
      )
      .when((run.lanes ?? []).length === 0, (el) => el.children(this.statusPills(t, change, run)));
  }

  /** Sequential runs keep their round, verify, and review pills in the strip. */
  statusPills(t, change, run) {
    const pills = [];
    if (run.round) {
      pills.push(
        pill(
          t,
          `round ${run.round}${run.max_rounds ? `/${run.max_rounds}` : ""}`,
          t.muted,
        ),
      );
    }
    if (run.verify) {
      pills.push(
        pill(
          t,
          `verify ${run.verify}`,
          /^failed/i.test(run.verify) ? t.blocked : t.done,
        ),
      );
    }
    if (run.review) {
      const label =
        `review ${run.review.verdict || "unreadable"}` +
        ` · ${plural(run.review.blockers, "blocker", "blockers")}` +
        ` · ${plural(run.review.nits, "nit", "nits")}`;
      pills.push(pill(t, label, reviewTone(t, run.review.verdict), reviewDocument(change, run)));
    }
    if (!pills.length) return [];
    return [h_flex().gap(4).items_center().flex_wrap().children(pills)];
  }

  /** Folds completed ranges and the untouched tail into clickable summaries. */
  phasePlan(t, change) {
    const phases = change.phases ?? [];
    if (!phases.length) return [];
    const active = activePhaseNumbers(change);
    const lastActive = phases.reduce(
      (last, phase, index) => (active.has(phase.number) ? index : last),
      -1,
    );
    const nodes = [];
    let index = 0;
    while (index < phases.length) {
      const phase = phases[index];
      if (isPhaseComplete(phase) && !active.has(phase.number)) {
        let end = index;
        while (
          end < phases.length &&
          isPhaseComplete(phases[end]) &&
          !active.has(phases[end].number)
        ) {
          end++;
        }
        nodes.push(...this.phaseRange(t, phases.slice(index, end), "done"));
        index = end;
        continue;
      }
      if (
        isPhaseUntouched(phase) &&
        !active.has(phase.number) &&
        index > lastActive
      ) {
        let end = index;
        while (
          end < phases.length &&
          isPhaseUntouched(phases[end]) &&
          !active.has(phases[end].number)
        ) {
          end++;
        }
        nodes.push(...this.phaseRange(t, phases.slice(index, end), "queued"));
        index = end;
        continue;
      }
      nodes.push(this.phaseRow(t, phase, active.has(phase.number)));
      index++;
    }
    return nodes;
  }

  phaseRange(t, group, kind) {
    const expanded =
      kind === "done" ? this.expandedDonePhases : this.expandedQueuedPhases;
    if (expanded) return group.map((phase) => this.phaseRow(t, phase, false));
    return [this.phaseSummary(t, group, kind)];
  }

  phaseSummary(t, group, kind) {
    const first = group[0].number;
    const last = group[group.length - 1].number;
    const done = group.reduce((sum, phase) => sum + (Number(phase.tasks_done) || 0), 0);
    const total = group.reduce((sum, phase) => sum + (Number(phase.tasks_total) || 0), 0);
    const range = first === last ? `Phase ${first}` : `Phases ${first}–${last}`;
    const mark = kind === "done" ? "✓" : "○";
    return h_flex()
      .id(`good-vibes-phases-${kind}-${first}`)
      .flex_none()
      .px(4)
      .py(3)
      .gap(5)
      .items_center()
      .rounded(5)
      .cursor_pointer()
      .hover((s) => s.bg(t.hover))
      .on_click((_e, cx) => {
        if (kind === "done") this.expandedDonePhases = !this.expandedDonePhases;
        else this.expandedQueuedPhases = !this.expandedQueuedPhases;
        cx.notify();
      })
      .child(
        div()
          .text_size(10.5)
          .text_color(kind === "done" ? t.done : t.dim)
          .child(`${mark} ${range} · ${done}/${total} tasks`),
      );
  }

  phaseRow(t, phase, active) {
    const done = Number(phase.tasks_done) || 0;
    const total = Number(phase.tasks_total) || 0;
    const complete = isPhaseComplete(phase);
    return h_flex()
      .id(`good-vibes-phase-${phase.number}`)
      .flex_none()
      .px(4)
      .py(2)
      .gap(6)
      .items_center()
      .child(
        div()
          .flex_none()
          .w(18)
          .text_size(10)
          .text_color(active ? t.accent : t.dim)
          .child(String(phase.number)),
      )
      .child(
        div()
          .flex_1()
          .min_w(0)
          .text_size(11)
          .truncate()
          .text_color(active ? t.foreground : t.muted)
          .child(phase.name || `Phase ${phase.number}`),
      )
      .child(
        div()
          .flex_none()
          .text_size(10)
          .text_color(complete ? t.done : t.dim)
          .child(`${done}/${total}`),
      );
  }

  /** A top-of-card banner that puts the cause and the recovery action first. */
  stopBanner(t, change, run, blocked) {
    const first = blocked[0] ?? null;
    const peekable = blocked.find((entry) => entry.terminal) ?? null;
    const reason = cleanStopReason(run.stop_reason);
    const resume = resumeButton(change, run);
    const title = first ? `${roleLabel(first.role.role)} needs you` : "Run stopped";
    return v_flex()
      .id("good-vibes-stop-banner")
      .flex_none()
      .p(8)
      .gap(4)
      .rounded(6)
      .bg(t.blocked + "14")
      .border_1()
      .border_color(t.blocked)
      .child(
        h_flex()
          .gap(6)
          .items_center()
          .flex_wrap()
          .child(div().text_size(11.5).font_semibold().text_color(t.blocked).child(title))
          .when(Boolean(peekable), (el) =>
            el.child(
              smallButton(
                t,
                `good-vibes-peek-${peekable.role.team || "team"}-${peekable.role.role}`,
                `Peek ${roleLabel(peekable.role.role)}`,
                () =>
                  runCommand("terminal.peek", { terminal: peekable.terminal.address }),
              ),
            ),
          )
          .when(Boolean(resume), (el) => el.child(resume)),
      )
      .when(Boolean(reason), (el) =>
        el.child(div().text_size(10.5).text_color(t.foreground).truncate().child(reason)),
      );
  }

  /** Phase lane cards for a parallel group, with queued phases folded away. */
  laneRows(t, run, live, pinned) {
    const roles = run.roles ?? [];
    const lanes = (run.lanes ?? []).map((lane) => {
      const entries = roles
        .filter((role) => (role.team || "") === lane.team)
        .map((role) => ({ role, terminal: matchTerminal(live, run.id, role) }));
      const blocked = entries.some((entry) =>
        isRoleBlocked(run, lane, entry.role, entry.terminal),
      );
      const liveHere = entries.some((entry) => Boolean(entry.terminal));
      const done = Number(lane.tasks_done) || 0;
      const total = Number(lane.tasks_total) || 0;
      const completed = (total > 0 && done >= total) || lane.status === "done";
      const queued = !blocked && !liveHere && done === 0 && Number(lane.round) <= 1 && !completed;
      return {
        lane,
        entries,
        blocked,
        completed,
        queued,
        active: !blocked && !queued && !completed,
      };
    });
    const visible = lanes
      .filter((state) => !state.queued)
      .sort((a, b) => laneRank(a) - laneRank(b));
    const queued = lanes.filter((state) => state.queued);
    const nodes = [];
    for (const state of visible) nodes.push(this.laneCard(t, run, state, pinned));
    if (queued.length) nodes.push(this.queuedLanes(t, run, queued, pinned));
    const order = visible
      .flatMap((state) => state.entries.map((entry) => entry.terminal?.address))
      .filter(Boolean);
    if (order.length && panelFocused(this.pane)) setAgentOrder(order);
    return nodes;
  }

  laneCard(t, run, state, pinned) {
    const { lane, entries, blocked } = state;
    const phaseName = lane.phase_name || "";
    const title = /^phase\s/i.test(phaseName)
      ? phaseName
      : `Phase ${lane.phase}${phaseName ? `: ${phaseName}` : ""}`;
    const tree = laneWorktreeButton(run, lane);
    return v_flex()
      .id(`good-vibes-lane-${lane.team || lane.number}`)
      .flex_none()
      .p(7)
      .gap(4)
      .rounded(6)
      .bg(t.background)
      .when(blocked, (el) => el.bg(t.blocked + "10").border_1().border_color(t.blocked))
      .child(
        h_flex()
          .gap(6)
          .items_center()
          .child(div().size(6).rounded(3).bg(laneTone(t, lane, blocked)))
          .child(
            div()
              .flex_1()
              .min_w(0)
              .text_size(11.5)
              .font_medium()
              .truncate()
              .child(title),
          )
          .child(
            div()
              .flex_none()
              .text_size(10)
              .text_color(t.muted)
              .child(`${Number(lane.tasks_done) || 0}/${Number(lane.tasks_total) || 0}`),
          )
          .when(Boolean(lane.max_rounds), (el) =>
            el.child(
              div()
                .flex_none()
                .text_size(10)
                .text_color(t.dim)
                .child(`r${lane.round}/${lane.max_rounds}`),
            ),
          )
          .when(Boolean(tree), (el) => el.child(tree)),
      )
      .when((blocked || state.active) && Boolean(lane.task_text), (el) =>
        el.child(div().text_size(10.5).text_color(t.muted).truncate().child(lane.task_text)),
      )
      .when(entries.length > 0, (el) =>
        el.child(
          h_flex()
            .gap(4)
            .items_center()
            .flex_wrap()
            .children(entries.map((entry) => this.agentPill(t, run, lane, entry, pinned))),
        ),
      );
  }

  agentPill(t, run, lane, { role, terminal }, pinned) {
    const blocked = isRoleBlocked(run, lane, role, terminal);
    const observed = terminalStatus(terminal) ?? lane.status;
    const status = blocked ? "needs you" : (observed || "not running");
    const tone = blocked ? t.blocked : statusTone(t, observed);
    const override = laneOverridesModel(run, role);
    const meta = override ? shortModel(role.model) || role.harness : "";
    return h_flex()
      .id(`good-vibes-role-${role.team || "team"}-${role.role}`)
      .flex_none()
      .h(22)
      .px(6)
      .gap(4)
      .items_center()
      .rounded(4)
      .border_1()
      .border_color(blocked ? t.blocked : t.border)
      .bg(blocked ? t.blocked + "18" : t.background)
      .when(Boolean(terminal), (el) =>
        el.cursor_pointer().hover((s) => s.bg(t.hover)).on_click((_e, cx) => {
          cx.stop_propagation();
          runCommand("terminal.peek", { terminal: terminal.address });
        }),
      )
      .child(div().size(5).rounded(3).bg(tone))
      .child(div().text_size(9.5).text_color(t.foreground).child(roleLabel(role.role)))
      .when(Boolean(meta), (el) =>
        el.child(div().text_size(9).text_color(t.dim).child(meta)),
      )
      .child(div().text_size(9).text_color(tone).child(status))
      .when(Boolean(terminal), (el) => el.child(pinButton(t, terminal, pinned)));
  }

  queuedLanes(t, run, queued, pinned) {
    if (this.expandedQueuedLanes) {
      return v_flex()
        .gap(3)
        .children(queued.map((state) => this.laneCard(t, run, state, pinned)));
    }
    const phases = queued.map((state) => state.lane.phase);
    const first = Math.min(...phases);
    const last = Math.max(...phases);
    const range = first === last ? `Phase ${first}` : `Phases ${first}–${last}`;
    return h_flex()
      .id("good-vibes-queued-lanes")
      .flex_none()
      .px(4)
      .py(3)
      .rounded(5)
      .cursor_pointer()
      .hover((s) => s.bg(t.hover))
      .on_click((_e, cx) => {
        this.expandedQueuedLanes = !this.expandedQueuedLanes;
        cx.notify();
      })
      .child(
        div()
          .text_size(10.5)
          .text_color(t.dim)
          .child(`+ ${queued.length} queued phases (${range}) — not started`),
      );
  }

  /** A sequential run's current phase and its agent rows. */
  sequentialTeam(t, run, live, pinned) {
    const nodes = [];
    const phase = run.phase_name || (run.phase ? `Phase ${run.phase}` : "");
    const task = run.task_text || (run.task ? `Task ${run.task}` : "");
    if (phase || task) {
      nodes.push(
        v_flex()
          .gap(2)
          .child(div().text_size(11.5).text_color(t.foreground).truncate().child(phase || "—"))
          .when(Boolean(task), (el) =>
            el.child(div().text_size(11).text_color(t.muted).truncate().child(task)),
          ),
      );
    }
    const order = [];
    for (const role of run.roles ?? []) {
      const terminal = matchTerminal(live, run.id, role);
      if (terminal) order.push(terminal.address);
      nodes.push(this.teamRow(t, run, role, terminal, pinned.has(terminal?.address)));
    }
    if (order.length && panelFocused(this.pane)) setAgentOrder(order);
    return nodes;
  }

  teamRow(t, run, role, terminal, pinned) {
    const blocked = isRoleBlocked(run, null, role, terminal);
    const status = blocked ? "needs you" : terminalStatus(terminal);
    const tone = blocked ? t.blocked : statusTone(t, status);
    const id = `${role.team || "team"}-${role.role}`;
    const meta = [role.harness, shortModel(role.model)].filter(Boolean).join(" · ") || "—";
    return h_flex()
      .id(`good-vibes-team-${id}`)
      .h(34)
      .flex_none()
      .px(6)
      .gap(6)
      .items_center()
      .rounded(6)
      .when(blocked, (el) => el.bg(t.blocked + "18").border_1().border_color(t.blocked))
      .when(!blocked, (el) => el.hover((s) => s.bg(t.hover)))
      .when(Boolean(terminal), (el) =>
        el.cursor_pointer().on_click(() =>
          runCommand("terminal.peek", { terminal: terminal.address }),
        ),
      )
      .child(
        v_flex()
          .flex_1()
          .min_w(0)
          .gap(1)
          .child(
            h_flex()
              .gap(5)
              .items_center()
              .child(div().text_size(11.5).font_medium().truncate().child(roleLabel(role.role)))
              .when(blocked, (el) =>
                el.child(
                  div()
                    .flex_none()
                    .px(4)
                    .py(1)
                    .rounded(3)
                    .bg(t.blocked + "26")
                    .text_size(9)
                    .font_semibold()
                    .text_color(t.blocked)
                    .child("needs you"),
                ),
              ),
          )
          .child(div().text_size(9.5).text_color(t.dim).truncate().child(meta)),
      )
      .child(
        h_flex()
          .flex_none()
          .gap(3)
          .items_center()
          .child(div().size(6).rounded(3).bg(tone))
          .child(div().text_size(9).text_color(tone).child(status ?? "not running")),
      )
      .when(Boolean(terminal), (el) => el.child(pinButton(t, terminal, pinned)));
  }
}

function footer(t, text, color) {
  return div().flex_none().px(12).py(6).border_t(1).border_color(t.border).text_size(11).text_color(color).child(text);
}

// panelFocused reports whether this copy of the panel has the app's focus. The
// shipped agents list owns agent.next whenever the panel is not the focus.
function panelFocused(pane) {
  const current = focused();
  if (!current?.pane) return false;
  if (pane && current.pane === pane) return true;
  const shown = panes().find((candidate) => candidate.pane === current.pane);
  return shown?.mod === "good-vibes" && shown?.terminal === null;
}

function liveTerminals() {
  return (terminals() ?? []).filter((terminal) => terminal?.state !== "finished");
}

function pinnedAgents() {
  return new Set((agents() ?? []).filter((agent) => agent.pinned).map((agent) => agent.address));
}

// matchTerminal finds the live agent a role started: same run and base role,
// and the same team when the run has lanes.
function matchTerminal(live, runID, role) {
  return (
    live.find((terminal) => {
      const labels = terminal?.labels ?? {};
      if (labels["gv.run"] !== runID || labels["gv.role"] !== role.role) return false;
      return role.team ? labels["gv.team"] === role.team : !labels["gv.team"];
    }) ?? null
  );
}

function terminalStatus(terminal) {
  if (!terminal) return null;
  const status = terminal.status ?? terminal.report?.state ?? terminal.report?.status;
  return typeof status === "string" ? status : (status?.state ?? null);
}

function statusTone(t, status) {
  return status ? (t[status] ?? t.dim) : t.dim;
}

function laneTone(t, lane, blocked) {
  if (blocked) return t.blocked;
  if (lane.status === "done") return t.done;
  if (lane.status === "running") return t.working;
  if (lane.status === "stopped") return t.blocked;
  return t.dim;
}

function laneRank(state) {
  if (state.blocked) return 0;
  if (state.active) return 1;
  return 2;
}

// isRoleBlocked matches a base role or its lane-qualified form, and falls back
// to the agent named in the stop reason.
function isRoleBlocked(run, lane, role, terminal) {
  if (!run) return false;
  if (lane?.pending && lane.pending === role.role) return true;
  if (run.pending === role.role) return true;
  if (role.team && run.pending === `${role.role}-${role.team}`) return true;
  if (terminalStatus(terminal) === "blocked") return true;
  const reason = String(run.stop_reason ?? "").toLowerCase();
  if (!reason) return false;
  return [role.role, roleLabel(role.role), terminal?.name].some(
    (name) => name && reason.includes(String(name).toLowerCase()),
  );
}

function blockedAgents(run, live) {
  const found = [];
  const lanes = run.lanes ?? [];
  const groups = lanes.length
    ? lanes.map((lane) => ({ lane, team: lane.team }))
    : [{ lane: null, team: "" }];
  for (const group of groups) {
    for (const role of run.roles ?? []) {
      if ((role.team || "") !== group.team) continue;
      const terminal = matchTerminal(live, run.id, role);
      if (isRoleBlocked(run, group.lane, role, terminal)) {
        found.push({ lane: group.lane, role, terminal });
      }
    }
  }
  return found;
}

function shouldStopBanner(run, blocked) {
  return run.status === "stopped" || run.status === "failed" || blocked.length > 0;
}

// cleanStopReason strips nested role prefixes and the transcript path so the
// banner shows the core message.
function cleanStopReason(reason) {
  let text = String(reason ?? "").trim();
  text = text.replace(/^(\s*(?:worker|reviewer[- ]\d+(?:-p\d+)?)\s*:\s*)+/i, "");
  text = text.replace(/^prompt\s+\S+\s+in\s+\S+:\s*/i, "");
  text = text.replace(/;\s*transcript:\s*\S+.*$/i, "");
  return text.trim() || String(reason ?? "").trim();
}

function roleLabel(role) {
  if (role === "worker") return "Worker";
  const reviewer = /^reviewer-(\d+)$/.exec(role ?? "");
  if (reviewer) return `Reviewer ${reviewer[1]}`;
  return role || "Agent";
}

function projectName(path) {
  return path.replace(/\/+$/, "").split(/[\\/]/).pop() || path;
}

function runStatus(t, run) {
  const tone = runTone(t, run.status);
  return h_flex()
    .flex_none()
    .gap(4)
    .items_center()
    .child(div().size(6).rounded(3).bg(tone))
    .child(div().text_size(10).text_color(tone).child(runLabel(run)));
}

function lifecyclePill(t, change) {
  return div()
    .flex_none()
    .px(6)
    .py(1)
    .rounded(4)
    .bg(t.background)
    .text_size(10)
    .text_color(changeTone(t, change.status))
    .child(changeLabel(change));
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
      el.cursor_pointer().hover((s) => s.bg(t.hover)).on_click((_e, cx) => {
        cx.stop_propagation();
        onClick();
      }),
    )
    .child(div().child(label));
}

function smallButton(t, id, label, onClick) {
  return h_flex()
    .id(id)
    .h(20)
    .flex_none()
    .px(7)
    .items_center()
    .rounded(4)
    .border_1()
    .border_color(t.blocked)
    .text_size(9.5)
    .text_color(t.blocked)
    .cursor_pointer()
    .hover((s) => s.bg(t.blocked + "18"))
    .on_click((_e, cx) => {
      cx.stop_propagation();
      onClick();
    })
    .child(label);
}

function pinButton(t, terminal, pinned) {
  return h_flex()
    .id(`good-vibes-pin-${terminal.address}`)
    .h(18)
    .px(4)
    .flex_none()
    .items_center()
    .rounded(3)
    .border_1()
    .border_color(t.border)
    .text_size(8.5)
    .text_color(pinned ? t.accent : t.muted)
    .cursor_pointer()
    .hover((s) => s.bg(t.hover).text_color(t.foreground))
    .on_click((_e, cx) => {
      cx.stop_propagation();
      runCommand("terminal.pin", { terminal: terminal.address, pinned: !pinned });
    })
    .child(pinned ? "pinned" : "pin");
}

// activePhaseNumbers is the set of phases the plan keeps expanded: partially
// done phases, the run's current phase, running or stopped lanes, and the
// first open phase when nothing is running.
function activePhaseNumbers(change) {
  const run = change.run;
  const active = new Set();
  for (const phase of change.phases ?? []) {
    const done = Number(phase.tasks_done) || 0;
    const total = Number(phase.tasks_total) || 0;
    if (done > 0 && done < total) active.add(phase.number);
  }
  if (run?.phase) active.add(run.phase);
  for (const lane of run?.lanes ?? []) {
    if (lane.status === "running" || lane.status === "stopped") active.add(lane.phase);
  }
  if (active.size === 0) {
    const firstOpen = (change.phases ?? []).find(
      (phase) => (Number(phase.tasks_done) || 0) < (Number(phase.tasks_total) || 0),
    );
    if (firstOpen) active.add(firstOpen.number);
  }
  return active;
}

function isPhaseComplete(phase) {
  const done = Number(phase.tasks_done) || 0;
  const total = Number(phase.tasks_total) || 0;
  return total > 0 && done >= total;
}

function isPhaseUntouched(phase) {
  return (Number(phase.tasks_done) || 0) === 0;
}

function segmentedProgress(t, change, done, total) {
  const phases = change.phases ?? [];
  if (!phases.length) return progress(t, done, total);
  const active = activePhaseNumbers(change);
  return h_flex()
    .h(4)
    .flex_1()
    .min_w(0)
    .gap(2)
    .rounded(2)
    .overflow_hidden()
    .children(
      phases.map((phase) => {
        const phaseDone = Number(phase.tasks_done) || 0;
        const phaseTotal = Number(phase.tasks_total) || 0;
        const complete = phaseTotal > 0 && phaseDone >= phaseTotal;
        const tone = complete
          ? t.done
          : phaseDone > 0 || active.has(phase.number)
            ? t.accent
            : t.border;
        return div()
          .h(4)
          .rounded(2)
          .bg(tone)
          .flex_grow(Math.max(phaseTotal, 1));
      }),
    );
}

function progress(t, done, total) {
  const pct = total > 0 ? Math.max(0, Math.min(100, (done / total) * 100)) : 0;
  return h_flex()
    .h(4)
    .flex_1()
    .min_w(0)
    .rounded(2)
    .overflow_hidden()
    .bg(t.border)
    .child(
      div()
        .h(4)
        .rounded(2)
        .bg(total > 0 && done >= total ? t.done : t.accent)
        .w(`${pct}%`),
    );
}

// shortModel drops provider path prefixes so a full harness path stays short.
function shortModel(model) {
  const value = String(model ?? "");
  if (!value.includes("/")) return value;
  const marker = value.lastIndexOf("/models/");
  if (marker >= 0) return value.slice(marker + "/models/".length);
  return value.split("/").pop();
}

function modelLabel(role) {
  return shortModel(role.model) || role.harness || "—";
}

// lineupSummary shows the shared lineup once, from the first lane's team.
function lineupSummary(run) {
  const roles = run?.roles ?? [];
  if (!roles.length) return "";
  const lanes = run?.lanes ?? [];
  const team = lanes.length ? lanes[0].team : "";
  const base = roles.filter((role) => (role.team || "") === team);
  const worker = base.find((role) => role.role === "worker");
  const reviewers = base.filter((role) => /^reviewer-\d+$/.test(role.role));
  const parts = [];
  if (worker) parts.push(`worker ${modelLabel(worker)}`);
  if (reviewers.length) {
    parts.push(
      `reviewer${reviewers.length > 1 ? "s" : ""} ${reviewers.map(modelLabel).join(", ")}`,
    );
  }
  return parts.length ? `Lineup: ${parts.join(" · ")}` : "";
}

// laneOverridesModel reports whether a role's lineup differs from the first
// lane's lineup for the same slot, so only overrides repeat the model.
function laneOverridesModel(run, role) {
  const lanes = run?.lanes ?? [];
  if (!lanes.length) return false;
  const base = (run.roles ?? []).find(
    (candidate) => (candidate.team || "") === lanes[0].team && candidate.role === role.role,
  );
  if (!base) return true;
  return base.harness !== role.harness || base.model !== role.model;
}

function changeLabel(change) {
  if (change.status === "proposed") return "waiting for accept";
  return change.status || "unknown";
}

function changeTone(t, status) {
  switch (status) {
    case "implementing":
      return t.ansi3;
    case "designed":
      return t.ansi4;
    case "done":
      return t.ansi2;
    case "rejected":
      return t.ansi1;
    default:
      return t.dim;
  }
}

function runLabel(run) {
  return run.status || "unknown";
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

function reviewTone(t, verdict) {
  if (/approv/i.test(verdict ?? "")) return t.done;
  if (/change|reject|fail/i.test(verdict ?? "")) return t.blocked;
  return t.muted;
}

function plural(count, one, many) {
  const n = Number(count) || 0;
  return `${n} ${n === 1 ? one : many}`;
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

// formatTokens shortens a token count: 950, 1.4k, 198k, 1.4M.
function formatTokens(count) {
  const n = Math.max(0, Number(count) || 0);
  if (n < 1000) return String(n);
  if (n < 1_000_000) return `${rounded(n / 1000)}k`;
  return `${rounded(n / 1_000_000)}M`;
}

function rounded(value) {
  return String(Math.round(value * 10) / 10);
}

// runCostValue prefers live usage spend and falls back to the checkpoint-only
// cost an older feed carries.
function runCostValue(run) {
  const usage = run?.usage ?? {};
  const live = Number(usage.cost_usd) || 0;
  if (usage.has_cost || live > 0) return live;
  if (run?.cost_usd != null) return Number(run.cost_usd) || 0;
  return null;
}

function elapsed(seconds) {
  const total = Math.max(0, Math.round(Number(seconds) || 0));
  if (total < 60) return `${total}s`;
  const minutes = Math.floor(total / 60);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  return `${hours}h ${minutes % 60}m`;
}
