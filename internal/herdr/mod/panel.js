// The good-vibes panel: the project's active changes, and the selected
// change's plan and latest run. It draws only what `status --json` and Herdr
// report.
import { View, div, svg } from "gpui-kit";
import { h_flex, v_flex } from "gpui-base";
import {
  agents,
  focused,
  notify,
  panes,
  run as runCommand,
  setAgentOrder,
  terminals,
  theme,
} from "herdr";
import { Feed } from "./feed.js";
import {
  acceptFindingsButton,
  changeDocumentButtons,
  checkLogDocument,
  finalReviewDocument,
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
    this.expandedDoneGroups = new Set();
    this.expandedQueuedGroups = new Set();
    this.expandedUsage = new Set();
    this.expandedPhaseUsage = new Set();
    this.notifiedHolds = new Set();
  }

  render(cx) {
    this.feed.checkProjects(cx);
    const t = theme();
    const rows = this.rows();
    this.noteHolds(rows);
    const selected = rows.find((row) => row.key === this.selected) ?? rows[0] ?? null;
    if (selected) this.selected = selected.key;
    return v_flex()
      .id("good-vibes")
      .size_full()
      .min_h(0)
      .bg(t.background)
      .text_color(t.foreground)
      .text_size(13)
      .child(this.header(t, rows.length, selected))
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

  header(t, count, selected) {
    const project = this.feed.project;
    const name = project ? projectName(project) : null;
    const run = selected?.change.run ?? null;
    const tone = run ? runTone(t, run.status) : t.muted;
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
      .child(svg("mods/good-vibes/icon.svg").size(18).flex_none().text_color(tone))
      .child(div().font_semibold().child(name ?? "good-vibes"))
      .child(div().text_size(11).text_color(t.dim).child(summary));
  }

  /**
   * A compact selector bar, shown only when more than one change exists.
   * Changes linked by depends_on sit in one bordered group, stacked top to
   * bottom in dependency order with arrows between rows. Unlinked changes
   * follow as plain chips.
   */
  switcher(t, rows) {
    const { groups, singles } = dependencyGroups(rows);
    let index = 0;
    const chip = (row) => this.switcherChip(t, row, index++);
    const groupBoxes = groups.map((levels, groupIndex) =>
      v_flex()
        .id(`good-vibes-switch-group-${groupIndex}`)
        .flex_none()
        .p(3)
        .gap(2)
        .items_center()
        .rounded(6)
        .border_1()
        .border_color(t.border)
        .children(
          levels.flatMap((level, levelIndex) => {
            const row = h_flex().gap(4).items_center().justify_center().flex_wrap().children(level.map(chip));
            if (levelIndex === 0) return [row];
            return [div().text_size(10).text_color(t.dim).child("↓"), row];
          }),
        ),
    );
    return h_flex()
      .id("good-vibes-switcher")
      .flex_none()
      .gap(6)
      .items_start()
      .flex_wrap()
      .children(groupBoxes)
      .children(singles.map(chip));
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
      .children(ratingChips(t, change.complexity, "", change.risk, ""))
      .when(Boolean(run), (el) => el.child(runStatus(t, run)))
      .when(!run && Boolean(change.waiting), (el) =>
        el.child(div().text_size(10).text_color(t.dim).child("waiting")),
      );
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
    const blocked = run ? blockedAgents(run, live) : [];
    const phases = change.phases ?? [];
    const done = Number(change.tasks_done) || 0;
    const total = Number(change.tasks_total) || 0;
    const lineup = run ? lineupSummary(run) : "";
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
      .children(this.phaseStream(t, change));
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
          .children(ratingChips(t, change.complexity, "", change.risk, ""))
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
      .when(Boolean(change.waiting), (el) => el.child(this.dependencyRow(t, change)))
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

  /**
   * The unfinished changes this one waits on, from the feed's depends_on. A
   * dependency that is an active change in this project selects it on click.
   */
  dependencyRow(t, change) {
    const keys = new Set(this.rows().map((row) => row.key));
    const pills = (change.depends_on ?? [])
      .filter((dep) => !dep.met)
      .map((dep) => {
        const key = `${change.project}\u0000${dep.slug}`;
        const tone = dep.state === "not found" ? t.ansi1 : changeTone(t, dep.state);
        const select = keys.has(key)
          ? (cx) => {
              this.selected = key;
              cx.notify();
            }
          : null;
        return pill(t, `${dep.slug} · ${dep.state}`, tone, select);
      });
    return h_flex()
      .id("good-vibes-depends")
      .flex_none()
      .gap(4)
      .items_center()
      .flex_wrap()
      .child(div().text_size(10).text_color(t.dim).child("waits on"))
      .children(pills);
  }

  /** Run-wide active time, token kinds, spend, branch, and the worktree control. */
  telemetryStrip(t, change, run) {
    const usage = run.usage ?? {};
    const active = Number(usage.duration_seconds) || 0;
    const wall = Number(run.elapsed_seconds) || 0;
    const time = activeTime(active, wall);
    const tokens = tokenStrip(usage);
    const cost = runCostValue(run);
    const trailing = [];
    if (cost != null) trailing.push(`$${cost.toFixed(2)}`);
    if (run.branch) trailing.push(run.branch);
    const tree = worktreeButton(run);
    const key = change.slug;
    const expanded = Boolean(run.usage) && this.expandedUsage.has(key);
    return v_flex()
      .id("good-vibes-telemetry")
      .flex_none()
      .gap(4)
      .when(Boolean(time) || Boolean(tokens) || trailing.length > 0 || Boolean(tree), (el) =>
        el.child(
          h_flex()
            .gap(8)
            .items_center()
            .justify_between()
            .child(this.telemetryText(t, time, tokens, trailing, key))
            .when(Boolean(tree), (child) => child.child(tree)),
        ),
      )
      .when(expanded, (el) =>
        el.child(
          this.usageDetail(
            t,
            `good-vibes-usage-${change.slug}`,
            run.usage,
            run.roles,
            run.cost_per_task,
          ),
        ),
      )
      .when((run.lanes ?? []).length === 0, (el) => el.children(this.statusPills(t, change, run)))
      .when(Boolean(forecastSummary(run)), (el) =>
        el.child(
          h_flex()
            .id("good-vibes-forecast")
            .flex_none()
            .gap(4)
            .items_center()
            .child(
              div()
                .text_size(10.5)
                .text_color(t.ansi3)
                .child(forecastSummary(run)),
            ),
        ),
      );
  }

  /** One telemetry line; the token kinds open the breakdown. */
  telemetryText(t, time, tokens, trailing, key) {
    const separator = () => div().flex_none().text_size(10.5).text_color(t.dim).child(" · ");
    const part = (text) => div().flex_none().text_size(10.5).text_color(t.dim).child(text);
    const children = [];
    if (time) children.push(part(time));
    if (tokens) {
      if (children.length) children.push(separator());
      children.push(
        div()
          .id(`good-vibes-tokens-${key}`)
          .flex_1()
          .min_w(0)
          .truncate()
          .text_size(10.5)
          .text_color(t.dim)
          .cursor_pointer()
          .hover((style) => style.text_color(t.foreground))
          .on_click((_e, cx) => {
            if (this.expandedUsage.has(key)) this.expandedUsage.delete(key);
            else this.expandedUsage.add(key);
            cx.notify();
          })
          .child(tokens),
      );
    }
    for (const text of trailing) {
      if (children.length) children.push(separator());
      children.push(part(text));
    }
    return h_flex().flex_1().min_w(0).items_center().children(children);
  }

  /** The four token kinds, hit rate, models, roles, and spend per task. */
  usageDetail(t, id, usage, roles, costPerTask) {
    if (!usage) return null;
    const models = usage.models ?? [];
    const sharing = (roles ?? []).filter((role) => Boolean(role.usage));
    return v_flex()
      .id(id)
      .flex_none()
      .p(6)
      .gap(3)
      .rounded(5)
      .bg(t.background)
      .border_1()
      .border_color(t.border)
      .child(
        div()
          .flex_none()
          .text_size(9.5)
          .text_color(t.muted)
          .child(usageKinds(usage)),
      )
      .when(models.length > 0, (el) =>
        el.children(
          models.map((model) =>
            h_flex()
              .gap(6)
              .items_center()
              .child(
                div()
                  .flex_1()
                  .min_w(0)
                  .text_size(9.5)
                  .text_color(t.foreground)
                  .truncate()
                  .child(shortModel(model.model) || "unknown"),
              )
              .child(
                div()
                  .flex_none()
                  .text_size(9)
                  .text_color(t.dim)
                  .child(
                    `${formatTokens(
                      (Number(model.input_tokens) || 0) + (Number(model.output_tokens) || 0),
                    )} tok`,
                  ),
              )
              .child(
                div()
                  .flex_none()
                  .text_size(9)
                  .text_color(t.dim)
                  .child(money(model.cost_usd, model.has_cost)),
              ),
          ),
        ),
      )
      .when(sharing.length > 0, (el) =>
        el.children(
          sharing.map((role) =>
            h_flex()
              .gap(6)
              .items_center()
              .child(
                div()
                  .flex_1()
                  .min_w(0)
                  .text_size(9.5)
                  .text_color(t.foreground)
                  .truncate()
                  .child(roleShareLabel(role)),
              )
              .child(
                div()
                  .flex_none()
                  .text_size(9)
                  .text_color(t.dim)
                  .child(agentDuration(Number(role.usage.duration_seconds) || 0)),
              )
              .child(
                div()
                  .flex_none()
                  .text_size(9)
                  .text_color(t.dim)
                  .child(money(role.usage.cost_usd, role.usage.has_cost)),
              )
              .child(
                div()
                  .flex_none()
                  .text_size(9)
                  .text_color(t.dim)
                  .child(roleCostShare(role)),
              ),
          ),
        ),
      )
      .when(costPerTask != null, (el) =>
        el.child(
          div()
            .flex_none()
            .text_size(9)
            .text_color(t.muted)
            .child(`$${(Number(costPerTask) || 0).toFixed(2)} / task`),
        ),
      );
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
    if (run.verify_fails > 0) {
      pills.push(
        pill(
          t,
          `verify ${run.verify_fails}${run.max_verify_fails ? `/${run.max_verify_fails}` : ""}`,
          t.blocked,
        ),
      );
    }
    const checks = checkPills(t, run.checks);
    if (checks.length) pills.push(...checks);
    else if (run.verify) pills.push(verifyPill(t, run.verify));
    if (run.review && currentCadence(change) !== "change") {
      const label =
        `review ${run.review.verdict || "unreadable"}` +
        ` · ${plural(run.review.issues, "issue", "issues")}`;
      pills.push(pill(t, label, reviewTone(t, run.review.verdict), reviewDocument(change, run)));
    }
    if (!pills.length) return [];
    return [h_flex().gap(4).items_center().flex_wrap().children(pills)];
  }

  /** One ascending phase stream: folded done and queued segments with active
   *  phases drawn inline. */
  phaseStream(t, change) {
    const run = change.run;
    const segments = change.segments ?? [];
    if (!segments.length) return [];
    const phases = new Map(phaseEntries(change).map((phase) => [phase.number, phase]));
    const live = liveTerminals();
    const pinned = pinnedAgents();
    const nodes = [];
    const order = [];
    for (const segment of segments) {
      if (segment.state === "active") {
        for (let number = segment.first; number <= segment.last; number++) {
          const phase = phases.get(number);
          if (!phase) continue;
          const agents = phaseAgents(run, phase, live);
          for (const entry of agents) {
            if (entry.terminal) order.push(entry.terminal.address);
          }
          nodes.push(this.phaseCard(t, change, phase, agents, pinned));
        }
        continue;
      }
      const key = segmentKey(change, segment);
      const expanded =
        segment.state === "done"
          ? this.expandedDoneGroups.has(key)
          : this.expandedQueuedGroups.has(key);
      if (expanded) {
        for (let number = segment.first; number <= segment.last; number++) {
          const phase = phases.get(number);
          if (phase) nodes.push(this.compactPhaseRow(t, phase));
        }
        continue;
      }
      nodes.push(this.segmentSummary(t, change, segment, key));
    }
    if (run?.final) nodes.push(this.finalGateCard(t, change, run.final));
    if (order.length && panelFocused(this.pane)) setAgentOrder(order);
    return nodes;
  }

  /** The whole-change gate after the last phase. */
  finalGateCard(t, change, gate) {
    const stage = gate.stage || "waiting";
    const checks = checkPills(t, gate.checks);
    const reviewers = (gate.reviewers ?? []).map((role) => {
      const model = role.model ? `:${role.model}` : "";
      return pill(t, `${roleLabel(role.role)} · ${role.harness}${model}`, t.muted);
    });
    if (gate.reviewers_from === "run" && reviewers.length) {
      reviewers.push(pill(t, "from run", t.dim));
    }
    const review = gate.review
      ? pill(
          t,
          `review ${gate.review.verdict || "unreadable"}` +
            ` · ${plural(gate.review.issues, "issue", "issues")}`,
          reviewTone(t, gate.review.verdict),
          finalReviewDocument(change),
        )
      : null;
    return v_flex()
      .id("good-vibes-final-gate")
      .flex_none()
      .p(7)
      .gap(4)
      .rounded(6)
      .bg(t.background)
      .child(
        h_flex()
          .gap(6)
          .items_center()
          .child(div().size(6).rounded(3).bg(gateTone(t, gate.stage)))
          .child(div().flex_1().text_size(11.5).font_medium().child("Final gate"))
          .child(div().flex_none().text_size(10).text_color(t.muted).child(stage))
          .when(Boolean(review), (el) => el.child(review)),
      )
      .when(checks.length > 0, (el) =>
        el.child(h_flex().gap(4).items_center().flex_wrap().children(checks)),
      )
      .when(reviewers.length > 0, (el) =>
        el.child(h_flex().gap(4).items_center().flex_wrap().children(reviewers)),
      );
  }

  /** One folded run of phases in the same state. */
  segmentSummary(t, change, segment, key) {
    const completed = segment.state === "done";
    const range =
      segment.first === segment.last
        ? `Phase ${segment.first}`
        : `Phases ${segment.first}–${segment.last}`;
    const mark = completed ? "✓" : "○";
    const parts = [`${mark} ${range}`, `${segment.tasks_done}/${segment.tasks_total} tasks`];
    if (completed) {
      // Count verdicts that actually ran. A phase keeps its own newest verdict
      // whether it ran alone or in a parallel group.
      const reviewed = phaseEntries(change).filter(
        (phase) =>
          phase.number >= segment.first &&
          phase.number <= segment.last &&
          Boolean(phase.review),
      ).length;
      if (reviewed > 0) parts.push(`${reviewed} reviewed`);
      const usage = segment.usage ?? {};
      const duration = Number(usage.duration_seconds) || 0;
      const tokens = (Number(usage.input_tokens) || 0) + (Number(usage.output_tokens) || 0);
      if (duration > 0) parts.push(elapsed(duration));
      if (tokens > 0) parts.push(`${formatTokens(tokens)} tok`);
      if (usage.has_cost || Number(usage.cost_usd) > 0) {
        parts.push(`$${(Number(usage.cost_usd) || 0).toFixed(2)}`);
      }
      if (segment.unlanded > 0) parts.push(`${segment.unlanded} unlanded`);
    }
    const kind = completed ? "done" : "queued";
    return h_flex()
      .id(`good-vibes-${kind}-segment-${segment.first}-${segment.last}`)
      .flex_none()
      .px(4)
      .py(3)
      .gap(5)
      .items_center()
      .rounded(5)
      .cursor_pointer()
      .hover((s) => s.bg(t.hover))
      .on_click((_e, cx) => {
        const expanded = completed ? this.expandedDoneGroups : this.expandedQueuedGroups;
        if (expanded.has(key)) expanded.delete(key);
        else expanded.add(key);
        cx.notify();
      })
      .child(
        div()
          .text_size(10.5)
          .text_color(completed ? t.done : t.dim)
          .child(parts.join(" · ")),
      )
      .children(
        ratingChips(
          t,
          segment.complexity,
          segment.complexity_reason,
          segment.risk,
          segment.risk_reason,
        ),
      );
  }

  compactPhaseRow(t, phase) {
    const complete = phase.state === "done";
    const title = cleanPhaseTitle(phase);
    const telemetry = phaseTelemetry(phase.usage);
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
          .text_color(complete ? t.done : t.dim)
          .child(String(phase.number)),
      )
      .child(
        div()
          .flex_1()
          .min_w(0)
          .text_size(11)
          .truncate()
          .text_color(complete ? t.muted : t.dim)
          .child(title || "—"),
      )
      .children(
        ratingChips(
          t,
          phase.complexity,
          phase.complexityReason,
          phase.risk,
          phase.riskReason,
        ),
      )
      .when(Boolean(telemetry), (el) =>
        el.child(div().flex_none().text_size(9.5).text_color(t.dim).child(telemetry)),
      )
      .child(
        div()
          .flex_none()
          .text_size(10)
          .text_color(complete ? t.done : t.dim)
          .child(`${phase.tasksDone}/${phase.tasksTotal}`),
      );
  }

  /** One active or blocked phase, with its own progress, telemetry, and agents. */
  phaseCard(t, change, phase, agents, pinned) {
    const run = change.run;
    const lane = phase.lane;
    const blocked =
      Boolean(lane ? lane.blocker : run?.blocker) ||
      Boolean(lane?.pending) ||
      agents.some((entry) => isRoleBlocked(run, lane, entry.role, entry.terminal));
    const tone = lane ? laneTone(t, lane, blocked) : runTone(t, run?.status);
    const telemetry = phaseTelemetry(phase.usage);
    const detailKey = `phase:${change.slug}:${phase.number}`;
    const expanded = Boolean(phase.usage) && this.expandedPhaseUsage.has(detailKey);
    const round = lane
      ? roundLabel(lane)
      : phase.number === run?.phase
        ? roundLabel(run)
        : "";
    const task = lane ? lane.task_text : (run?.task_text ?? "");
    const tree = lane ? laneWorktreeButton(run, lane) : null;
    const checks = lane ? checkPills(t, lane.checks) : [];
    // Older state has no check rows; fall back to its one-word verify pill.
    const verify = lane && !checks.length ? verifyPill(t, lane.verify) : null;
    const review = lane?.review
      ? reviewPill(t, change, lane.review)
      : null;
    // A change-cadence phase has no review of its own; the final gate covers
    // it. The label comes from the feed, and reads "no review" when no
    // reviewer will run at all.
    const reviewAtEnd =
      phase.cadence === "change" && phase.reviewLabel
        ? pill(t, phase.reviewLabel, t.dim)
        : null;
    return v_flex()
      .id(`good-vibes-phase-${phase.number}`)
      .flex_none()
      .p(7)
      .gap(4)
      .rounded(6)
      .bg(t.background)
      .when(blocked, (el) => el.bg(t.blocked + "10").border_1().border_color(t.blocked))
      .child(
        h_flex()
          .id(`good-vibes-phase-header-${change.slug}-${phase.number}`)
          .gap(6)
          .items_center()
          .when(Boolean(phase.usage), (el) =>
            el.cursor_pointer().on_click((_e, cx) => {
              if (this.expandedPhaseUsage.has(detailKey)) this.expandedPhaseUsage.delete(detailKey);
              else this.expandedPhaseUsage.add(detailKey);
              cx.notify();
            }),
          )
          .child(div().size(6).rounded(3).bg(tone))
          .child(
            div()
              .flex_1()
              .min_w(0)
              .text_size(11.5)
              .font_medium()
              .truncate()
              .child(phaseTitle(phase)),
          )
          .children(
            ratingChips(
              t,
              phase.complexity,
              phase.complexityReason,
              phase.risk,
              phase.riskReason,
            ),
          )
          .child(
            div()
              .flex_none()
              .text_size(10)
              .text_color(t.muted)
              .child(`${phase.tasksDone}/${phase.tasksTotal}`),
          )
          .when(Boolean(round), (el) =>
            el.child(div().flex_none().text_size(10).text_color(t.dim).child(round)),
          )
          .when(Boolean(telemetry), (el) =>
            el.child(div().flex_none().text_size(9.5).text_color(t.dim).child(telemetry)),
          )
          .when(Boolean(verify), (el) => el.child(verify))
          .when(Boolean(reviewAtEnd), (el) => el.child(reviewAtEnd))
          .when(Boolean(review), (el) => el.child(review))
          .when(Boolean(tree), (el) => el.child(tree)),
      )
      .when(expanded, (el) =>
        el.child(
          this.usageDetail(
            t,
            `good-vibes-phase-usage-${change.slug}-${phase.number}`,
            phase.usage,
            phase.roles,
            phase.costPerTask,
          ),
        ),
      )
      .when(checks.length > 0, (el) =>
        el.child(h_flex().gap(4).items_center().flex_wrap().children(checks)),
      )
      .when(Boolean(task), (el) =>
        el.child(div().text_size(10.5).text_color(t.muted).truncate().child(task)),
      )
      .when(agents.length > 0, (el) =>
        el.child(
          h_flex()
            .gap(4)
            .items_center()
            .flex_wrap()
            .children(agents.map((entry) => this.agentPill(t, run, lane, entry, pinned))),
        ),
      );
  }

  /**
   * Raises one notification per live hold. The key carries the run, lane, role,
   * and start, so a feed poll or a redraw never repeats one.
   */
  noteHolds(rows = this.rows()) {
    if (!this.notifiedHolds) this.notifiedHolds = new Set();
    const now = Date.now();
    for (const { change } of rows) {
      const run = change?.run;
      if (!run || run.status !== "running") continue;
      for (const { blocker, hold } of runHolds(run)) {
        if (!holdLive(hold, now)) continue;
        if (hold.kind === "retry") continue;
        const key = [run.id, blocker?.lane ?? 0, blocker?.role ?? "", hold.since ?? ""].join(
          "\u0000",
        );
        if (this.notifiedHolds.has(key)) continue;
        this.notifiedHolds.add(key);
        notify({
          title: `good-vibes: ${change.slug} needs you`,
          body: holdHeading(hold, blocker),
          level: "warning",
        });
      }
    }
  }

  /** A top-of-card banner that puts the saved blocker and its recovery action first. */
  stopBanner(t, change, run, blocked) {
    const blocker = resolvedBlocker(run);
    const held = liveHold(run);
    const first = blocked[0] ?? null;
    const terminal = blocker
      ? blockerTerminal(run, blocker, liveTerminals())
      : (blocked.find((entry) => entry.terminal)?.terminal ?? null);
    const label = blocker
      ? roleLabel(blocker.role)
      : first
        ? roleLabel(first.role.role)
        : "";
    const reason = cleanStopReason(run.stop_reason);
    const resume = resumeButton(change, run);
    const accept = acceptFindingsButton(change, run);
    const title = held
      ? holdHeading(held.hold, held.blocker)
      : label
        ? `${label} needs you`
        : "Run stopped";
    const meta = blocker ? blockerMeta(blocker) : "";
    const question = blocker ? String(blocker.question ?? "").trim() : "";
    const remedy = blocker ? String(blocker.remedy ?? "").trim() : "";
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
          .when(Boolean(terminal), (el) =>
            el.child(
              smallButton(
                t,
                blocker
                  ? `good-vibes-open-${blocker.role}`
                  : `good-vibes-open-${first.role.team || "team"}-${first.role.role}`,
                `Open ${label}`,
                () => openTerminal(terminal),
              ),
            ),
          )
          .when(Boolean(resume), (el) => el.child(resume))
          .when(Boolean(accept), (el) => el.child(accept)),
      )
      .when(Boolean(meta), (el) =>
        el.child(div().min_w(0).text_size(10).text_color(t.dim).child(meta)),
      )
      .when(Boolean(question), (el) =>
        el.child(
          div()
            .min_w(0)
            .text_size(10.5)
            .text_color(t.foreground)
            .child(`Question: ${question}`),
        ),
      )
      .when(Boolean(remedy), (el) =>
        el.child(div().min_w(0).text_size(10).text_color(t.muted).child(`Next: ${remedy}`)),
      )
      .when(!blocker && Boolean(reason), (el) =>
        el.child(div().text_size(10.5).text_color(t.foreground).truncate().child(reason)),
      );
  }

  agentPill(t, run, lane, { role, terminal }, pinned) {
    const blocked = isRoleBlocked(run, lane, role, terminal);
    const observed = terminalStatus(terminal) ?? lane?.status;
    const status = blocked ? "needs you" : (observed || "not running");
    const tone = blocked ? t.blocked : statusTone(t, observed);
    const override = laneOverridesModel(run, role);
    const meta = override ? shortModel(role.model) || role.harness : "";
    const telemetry = agentTelemetry(role.usage);
    const isPinned = Boolean(terminal) && pinned.has(terminal.address);
    return h_flex()
      .id(`good-vibes-role-${role.team || "team"}-${role.role}`)
      .flex_none()
      .h(22)
      .px(6)
      .gap(4)
      .items_center()
      .rounded(4)
      .border_1()
      .border_color(isPinned ? t.accent : blocked ? t.blocked : t.border)
      .bg(blocked ? t.blocked + "18" : isPinned ? t.selected : t.background)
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
      .when(Boolean(telemetry), (el) =>
        el.child(div().text_size(9).text_color(t.dim).child(`· ${telemetry}`)),
      )
      .when(Boolean(terminal), (el) => el.child(pinGlyph(t, terminal, isPinned)));
  }

}

function footer(t, text, color) {
  return div().flex_none().px(12).py(6).border_t(1).border_color(t.border).text_size(11).text_color(color).child(text);
}

// panelFocused reports whether this copy of the panel has the app's focus. The
// shipped agents list owns agent.next whenever the panel is not the focus.
/**
 * Splits switcher rows into dependency groups and unlinked singles. A group is
 * every active change in one project joined by depends_on, in any direction.
 * Each group is a list of rows: a change sits one row below its deepest
 * active dependency. Closed dependencies are met and draw nothing.
 */
function dependencyGroups(rows) {
  const byKey = new Map(rows.map((row) => [row.key, row]));
  const parents = new Map();
  for (const row of rows) {
    const deps = (row.change.depends_on ?? [])
      .map((dep) => `${row.project}\u0000${dep.slug}`)
      .filter((key) => byKey.has(key) && key !== row.key);
    parents.set(row.key, deps);
  }

  const root = new Map(rows.map((row) => [row.key, row.key]));
  const find = (key) => {
    while (root.get(key) !== key) key = root.get(key);
    return key;
  };
  for (const [key, deps] of parents) {
    for (const dep of deps) root.set(find(key), find(dep));
  }

  const level = new Map();
  const depth = (key, seen = new Set()) => {
    if (level.has(key)) return level.get(key);
    if (seen.has(key)) return 0; // a cycle; check reports it
    seen.add(key);
    const deps = parents.get(key);
    const value = deps.length ? 1 + Math.max(...deps.map((dep) => depth(dep, seen))) : 0;
    level.set(key, value);
    return value;
  };

  const members = new Map();
  for (const row of rows) {
    const group = find(row.key);
    if (!members.has(group)) members.set(group, []);
    members.get(group).push(row);
  }
  const groups = [];
  const singles = [];
  for (const list of members.values()) {
    if (list.length === 1) {
      singles.push(list[0]);
      continue;
    }
    const columns = [];
    for (const row of list) {
      const column = depth(row.key);
      (columns[column] ??= []).push(row);
    }
    groups.push(columns.filter(Boolean));
  }
  return { groups, singles };
}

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
// and the same team when the run has lanes. A warm spare carries the same
// role labels under gv.warm=1, so it is skipped: it is not the role's agent
// yet, and adopting it clears the label.
function matchTerminal(live, runID, role) {
  return (
    live.find((terminal) => {
      const labels = terminal?.labels ?? {};
      if (labels["gv.run"] !== runID || labels["gv.role"] !== role.role) return false;
      if (labels["gv.warm"] === "1") return false;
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

// phaseEntries joins each feed phase with its lane by number, so a card can
// show the lane's worktree, review, and agents. The feed already includes
// lane-only phases.
function phaseEntries(change) {
  const run = change.run;
  const lanes = new Map((run?.lanes ?? []).map((lane) => [lane.phase, lane]));
  return (change.phases ?? [])
    .map((phase) => {
      const lane = lanes.get(phase.number) ?? null;
      return {
        number: phase.number,
        name: phase.name || lane?.phase_name || "",
        tasksDone: Number(phase.tasks_done) || 0,
        tasksTotal: Number(phase.tasks_total) || 0,
        state: phase.state,
        cadence: phase.cadence || "",
        complexity: phase.complexity || "",
        complexityReason: phase.complexity_reason || "",
        risk: phase.risk || "",
        riskReason: phase.risk_reason || "",
        reviewLabel: phase.review_label || "",
        review: phase.review ?? lane?.review ?? null,
        usage: phase.usage ?? lane?.usage ?? null,
        costPerTask: phase.cost_per_task ?? null,
        roles: (phase.roles ?? []).length ? phase.roles : (lane?.roles ?? []),
        lane,
      };
    })
    .sort((a, b) => a.number - b.number);
}

function segmentKey(change, segment) {
  return `${change.slug}:${segment.first}-${segment.last}`;
}

// cleanPhaseTitle drops a leading "Phase N:" so a card can add it once.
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

function phaseTelemetry(usage) {
  return usageTelemetry(usage, elapsed);
}

function agentTelemetry(usage) {
  return usageTelemetry(usage, agentDuration);
}

function usageTelemetry(usage, formatDuration) {
  if (!usage) return "";
  const parts = [];
  const duration = Number(usage.duration_seconds) || 0;
  const input = Number(usage.input_tokens) || 0;
  const output = Number(usage.output_tokens) || 0;
  if (duration > 0) parts.push(formatDuration(duration));
  if (input > 0 || output > 0) parts.push(`${formatTokens(input + output)} tok`);
  if (usage.has_cost || Number(usage.cost_usd) > 0) {
    parts.push(`$${(Number(usage.cost_usd) || 0).toFixed(2)}`);
  }
  return parts.join(" · ");
}

// tokenStrip is the one-line split: fresh input, cache reads, and output. The
// cache write and hit rate live in the detail block so the strip stays short.
function tokenStrip(usage) {
  const fresh = Number(usage?.fresh_input_tokens) || 0;
  const cached = Number(usage?.cache_read_tokens) || 0;
  const write = Number(usage?.cache_write_tokens) || 0;
  const output = Number(usage?.output_tokens) || 0;
  if (fresh === 0 && cached === 0 && write === 0 && output === 0) return "";
  return `${formatTokens(fresh)} new · ${formatTokens(cached)} cached · ${formatTokens(output)} out`;
}

// usageKinds names all four token kinds and the cache-read share of input.
function usageKinds(usage) {
  const fresh = Number(usage?.fresh_input_tokens) || 0;
  const cached = Number(usage?.cache_read_tokens) || 0;
  const write = Number(usage?.cache_write_tokens) || 0;
  const output = Number(usage?.output_tokens) || 0;
  const rate = usage?.cache_hit_rate;
  const hit = rate == null ? "" : ` (${Math.round(Number(rate) * 100)}%)`;
  return `new ${formatTokens(fresh)} · cached ${formatTokens(cached)}${hit} · cache write ${formatTokens(write)} · out ${formatTokens(output)}`;
}

// money prints a known spend, and a dash when the harness recorded none.
function money(amount, hasCost) {
  if (!hasCost) return "$—";
  return `$${(Number(amount) || 0).toFixed(2)}`;
}

function roleShareLabel(role) {
  const label = roleLabel(role.role);
  return role.team ? `${label} ${role.team}` : label;
}

// roleCostShare prints the role's fraction of known role spend. An unpriced
// role shows a dash, because zero there means "no known spend".
function roleCostShare(role) {
  if (!role.usage?.has_cost || role.cost_share == null) return "—";
  return `${Math.round(Number(role.cost_share) * 100)}%`;
}

function roundLabel(entry) {
  const parts = [];
  if (entry?.round) {
    parts.push(entry.max_rounds ? `r${entry.round}/${entry.max_rounds}` : `r${entry.round}`);
  }
  if (entry?.verify_fails > 0) {
    parts.push(
      entry.max_verify_fails
        ? `verify ${entry.verify_fails}/${entry.max_verify_fails}`
        : `verify ${entry.verify_fails}`,
    );
  }
  return parts.join(" · ");
}

// phaseAgents lists the lineup slots for one phase's lane, or the whole run
// lineup for a sequential phase. Phase roles carry phase-scoped usage, which is
// the right number for one agent slot; run-wide role usage repeats across lanes.
function phaseAgents(run, phase, live) {
  if (!run) return [];
  const team = phase.lane?.team ?? "";
  const roles = (phase.roles ?? []).length
    ? phase.roles
    : (run.roles ?? []).filter((role) => (role.team || "") === team);
  return roles.map((role) => ({ role, terminal: matchTerminal(live, run.id, role) }));
}

// checkPills draws one pill per verify check: glyph, name, and the time it
// took. A reused pass adds ↺ beside the glyph, because the gate took a stored
// pass instead of running the command. A failed pill opens its log as plain
// text. The rows come from the feed and stay after a verify ends, so the last
// result shows until the next one.
function checkPills(t, checks) {
  return (checks ?? []).map((check) => {
    const state = check.state || "queued";
    const timed = state === "running" || state === "passed" || state === "failed";
    const duration = timed ? checkDuration(check.duration_seconds) : "";
    const reused = check.reused ? "↺" : "";
    const label = [checkGlyph(state), reused, check.name, duration].filter(Boolean).join(" ");
    return pill(t, label, checkTone(t, state), checkLogDocument(check));
  });
}

// checkGlyph matches orchestrate.checkGlyph so every view draws one alphabet.
function checkGlyph(state) {
  switch (state) {
    case "running":
      return "●";
    case "passed":
      return "✓";
    case "failed":
      return "✗";
    case "skipped":
      return "–";
    default:
      return "○";
  }
}

function checkTone(t, state) {
  switch (state) {
    case "running":
      return t.working;
    case "passed":
      return t.done;
    case "failed":
      return t.blocked;
    default:
      return t.muted;
  }
}

// checkDuration keeps whole seconds, so a running check visibly moves.
function checkDuration(seconds) {
  return agentDuration(seconds);
}

function verifyPill(t, verify) {
  if (!verify) return null;
  return pill(t, `verify ${verify}`, /^failed/i.test(verify) ? t.blocked : t.done);
}

function reviewPill(t, change, review) {
  if (!review) return null;
  const label =
    `review ${review.verdict || "unreadable"}` +
    ` · ${plural(review.issues, "issue", "issues")}`;
  return pill(t, label, reviewTone(t, review.verdict), reviewDocument(change, { review }));
}

// isRoleBlocked matches a saved blocker, a base role or its lane-qualified
// form, and falls back to the agent named in the stop reason.
function isRoleBlocked(run, lane, role, terminal) {
  if (!run) return false;
  if (blockerMatchesRole(lane?.blocker ?? run.blocker, role)) return true;
  if (lane?.pending && lane.pending === role.role) return true;
  if (run.pending === role.role) return true;
  if (role.team && run.pending === `${role.role}-${role.team}`) return true;
  const live = terminalStatus(terminal);
  if (live === "blocked") return true;
  // A live pane that reports its own state outranks the stop reason. A run
  // that stops because "worker is still working" does not need a person to
  // answer the worker.
  if (live && live !== "error") return false;
  const reason = String(run.stop_reason ?? "").toLowerCase();
  if (!reason) return false;
  return [role.role, roleLabel(role.role), terminal?.name].some(
    (name) => name && reason.includes(String(name).toLowerCase()),
  );
}

// resolvedBlocker returns the feed's run blocker, or the first lane blocker in
// design order. The feed normally supplies the run level, and the lane fallback
// keeps an older or hand-written feed useful.
function resolvedBlocker(run) {
  if (!run) return null;
  if (run.blocker) return run.blocker;
  for (const lane of run.lanes ?? []) {
    if (lane?.blocker) return lane.blocker;
  }
  return null;
}

// runHolds returns every saved hold in design order: the run's own hold first,
// then each blocker. A retry saves no blocker, so the run-level hold is how the
// panel sees it. The run-level hold names its owning lane and role; the run
// blocker is the fallback for an older feed.
function runHolds(run) {
  if (!run) return [];
  const entries = [];
  if (run.hold) entries.push({ blocker: holdOwner(run), hold: run.hold });
  for (const blocker of [run.blocker, ...(run.lanes ?? []).map((lane) => lane?.blocker)]) {
    if (blocker?.hold) entries.push({ blocker, hold: blocker.hold });
  }
  const held = [];
  const seen = new Set();
  for (const { blocker, hold } of entries) {
    const key = `${blocker?.lane ?? 0}\u0000${blocker?.role ?? ""}\u0000${hold.since ?? ""}`;
    if (seen.has(key)) continue;
    seen.add(key);
    held.push({ blocker, hold });
  }
  return held;
}

// holdOwner returns the cursor a run-level hold belongs to. The feed carries its
// lane and role; an older feed only has the run blocker.
function holdOwner(run) {
  const hold = run?.hold;
  if (!hold) return null;
  if (hold.role || Number(hold.lane) > 0) {
    return { lane: Number(hold.lane) || 0, role: hold.role ?? "" };
  }
  return run.blocker ?? null;
}

// liveHold returns the first hold still waiting on a running run, in design
// order. A hold past its deadline reads as a stop, not a wait.
function liveHold(run) {
  if (!run || run.status !== "running") return null;
  const now = Date.now();
  return runHolds(run).find(({ hold }) => holdLive(hold, now)) ?? null;
}

function holdLive(hold, now = Date.now()) {
  if (!hold) return false;
  const until = Date.parse(hold.until ?? "");
  return !Number.isFinite(until) || until > now;
}

// holdHeading words a live hold the way the run view does, so the panel and
// the terminal agree.
function holdHeading(hold, blocker) {
  const until = holdClock(hold);
  switch (hold?.kind) {
    case "retry": {
      const tries = Number(hold.of) > 0 ? ` ${hold.try}/${hold.of}` : "";
      return `transient failure · retry${tries} at ${until}`;
    }
    case "pre-check": {
      return hold.check
        ? `pre-check ${hold.check} failed · rechecking, gives up at ${until}`
        : `pre-check failed · rechecking, gives up at ${until}`;
    }
    default: {
      const role = roleLabel(blockerRoleParts(blocker).role);
      return `${role} needs you · waiting ${holdWait(hold)}, gives up at ${until}`;
    }
  }
}

// holdClock formats a hold deadline as a wall clock time.
function holdClock(hold) {
  const until = new Date(hold?.until ?? "");
  if (Number.isNaN(until.getTime())) return "—";
  const hours = String(until.getHours()).padStart(2, "0");
  const minutes = String(until.getMinutes()).padStart(2, "0");
  return `${hours}:${minutes}`;
}

// holdWait renders the wait so far: seconds under a minute, then minutes, then
// hours and minutes.
function holdWait(hold) {
  const since = Date.parse(hold?.since ?? "");
  if (!Number.isFinite(since)) return "0s";
  const wait = Math.max(0, Date.now() - since);
  if (wait < 60000) return `${Math.floor(wait / 1000)}s`;
  if (wait < 3600000) return `${Math.floor(wait / 60000)}m`;
  return `${Math.floor(wait / 3600000)}h${Math.floor(wait / 60000) % 60}m`;
}

// blockerRoleParts splits a lane-qualified role such as reviewer-2-p1 into its
// base role and team, so the panel can match the agent labels the runner sets.
function blockerRoleParts(blocker) {
  const role = String(blocker?.role ?? "");
  const match = /^(.*)-p(\d+)$/.exec(role);
  if (!match) return { role, team: "" };
  return { role: match[1], team: `p${match[2]}` };
}

function blockerMatchesRole(blocker, role) {
  if (!blocker || !role) return false;
  const parts = blockerRoleParts(blocker);
  return parts.role === role.role && parts.team === (role.team || "");
}

// blockerTerminal finds the agent a saved blocker names. The agent name is the
// most exact match; the role labels cover an older record without one.
function blockerTerminal(run, blocker, live) {
  if (!blocker) return null;
  if (blocker.agent) {
    const named = live.filter((terminal) => terminal?.name === blocker.agent);
    const sameRun = named.find((terminal) => {
      const runID = terminal?.labels?.["gv.run"];
      return !runID || runID === run?.id;
    });
    if (sameRun) return sameRun;
  }
  const parts = blockerRoleParts(blocker);
  if (!parts.role) return null;
  return matchTerminal(live, run?.id, { role: parts.role, team: parts.team });
}

// blockerMeta names the phase and task a blocker was saved in, plus the agent
// a person must answer.
function blockerMeta(blocker) {
  const parts = [];
  if (Number(blocker?.phase) > 0) parts.push(`Phase ${blocker.phase}`);
  if (Number(blocker?.task) > 0) parts.push(`Task ${blocker.task}`);
  if (blocker?.agent) parts.push(`Herdr agent ${blocker.agent}`);
  return parts.join(" · ");
}

// openTerminal shows an agent's own pane, or peeks at a sub-agent that has no
// pane of its own. The person clicked, so this is an explicit focus change.
function openTerminal(terminal) {
  const address = terminal?.address;
  if (!address) return;
  const native = (panes() ?? []).some((pane) => pane?.terminal === address);
  runCommand(native ? "terminal.show" : "terminal.peek", { terminal: address });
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
  return (
    run.status === "stopped" ||
    run.status === "failed" ||
    Boolean(run.hold_expired) ||
    blocked.length > 0 ||
    Boolean(resolvedBlocker(run)) ||
    Boolean(liveHold(run))
  );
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
  const base = String(role ?? "").replace(/-p\d+$/, "");
  if (base === "worker") return "Worker";
  const reviewer = /^reviewer-(\d+)$/.exec(base);
  if (reviewer) return `Reviewer ${reviewer[1]}`;
  return base || "Agent";
}

// currentCadence is the running phase's review cadence, or empty outside a run.
function currentCadence(change) {
  const run = change?.run;
  if (!run) return "";
  const phase = (change.phases ?? []).find((entry) => entry.number === run.phase);
  return phase?.cadence ?? "";
}

// gateTone colors the final gate's stage dot.
function gateTone(t, stage) {
  switch (stage) {
    case "approved":
      return t.done;
    case "fix":
      return t.blocked;
    case "verify":
    case "review":
      return t.working;
    default:
      return t.dim;
  }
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

// ratingChips builds compact C:<level> and R:<level> badges colored by level
// (low=green, med=yellow, high=red). Each axis's reason is its hover text.
function ratingChips(t, complexity, complexityReason, risk, riskReason) {
  return [
    ratingChip(t, "C", complexity, complexityReason),
    ratingChip(t, "R", risk, riskReason),
  ].filter(Boolean);
}

function ratingTone(t, level) {
  switch (String(level ?? "").toLowerCase()) {
    case "low":
      return t.ansi2;
    case "medium":
      return t.ansi3;
    case "high":
      return t.ansi1;
    default:
      return t.muted;
  }
}

function ratingChip(t, prefix, level, reason) {
  const label = ratingLabel(level);
  if (!label) return null;
  return h_flex()
    .flex_none()
    .h(16)
    .px(4)
    .items_center()
    .rounded(3)
    .bg(t.background)
    .text_size(9)
    .text_color(ratingTone(t, level))
    .when(Boolean(reason), (el) => el.tooltip(reason))
    .child(`${prefix}:${label}`);
}

function ratingLabel(level) {
  switch (String(level ?? "").toLowerCase()) {
    case "low":
      return "low";
    case "medium":
      return "med";
    case "high":
      return "high";
    default:
      return String(level ?? "");
  }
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
        onClick(cx);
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

// pinGlyph is the compact pin toggle on an agent pill. The pill body focuses
// the agent; only the glyph toggles the pin.
function pinGlyph(t, terminal, pinned) {
  return div()
    .id(`good-vibes-pin-${terminal.address}`)
    .flex_none()
    .text_size(10)
    .text_color(pinned ? t.accent : t.dim)
    .cursor_pointer()
    .when(!pinned, (el) => el.opacity(0.55))
    .hover((s) => s.text_color(t.foreground).opacity(1))
    .on_click((_e, cx) => {
      cx.stop_propagation();
      runCommand("terminal.pin", { terminal: terminal.address, pinned: !pinned });
    })
    .child(pinned ? "★" : "☆");
}

// activePhaseNumbers is the set of phases the progress bar marks active.
function activePhaseNumbers(change) {
  const active = new Set();
  for (const phase of change.phases ?? []) {
    if (phase.state === "active") active.add(phase.number);
  }
  if (active.size === 0) {
    const firstOpen = (change.phases ?? []).find((phase) => phase.state !== "done");
    if (firstOpen) active.add(firstOpen.number);
  }
  return active;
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

// forecastSummary words the saved conflict forecast. It is empty when the
// newest checkpoint merges cleanly with the base branch.
function forecastSummary(run) {
  const forecast = run?.forecast;
  const conflicts = forecast?.conflicts ?? [];
  if (!conflicts.length) return "";
  if (forecast.summary) return forecast.summary;
  const branch = forecast.base_branch || "the base branch";
  const files = conflicts.join(", ");
  return `⚠ conflicts with ${branch} in ${conflicts.length} file${
    conflicts.length === 1 ? "" : "s"
  }: ${files}`;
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

// runCostValue reads the run's spend from its usage block.
function runCostValue(run) {
  const usage = run?.usage ?? {};
  const live = Number(usage.cost_usd) || 0;
  if (usage.has_cost || live > 0) return live;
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

// agentDuration keeps seconds for shorter agent turns, so 4m 12s stays
// distinct from 4m 48s.
function agentDuration(seconds) {
  const total = Math.max(0, Math.round(Number(seconds) || 0));
  if (total < 60) return `${total}s`;
  const minutes = Math.floor(total / 60);
  const rest = total % 60;
  if (minutes < 60) return rest ? `${minutes}m ${rest}s` : `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  const remainder = minutes % 60;
  return remainder ? `${hours}h ${remainder}m` : `${hours}h`;
}
