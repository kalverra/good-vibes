// The good-vibes panel: the project's active changes, and the selected
// change's latest run. It draws only what `status --json` and Herdr report.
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
import { runButtons } from "./actions.js";
import { worktreeButton } from "./spaces.js";

const REFRESH_MS = 15000;

export default class Panel extends View {
  init(pr, cx) {
    this.pane = pr?.pane ?? null;
    this.feed = new Feed();
    this.feed.start(cx);
    cx.timer.every(REFRESH_MS, (cx) => this.feed.refresh(cx));
    this.selected = null;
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
          .children(this.list(t, rows))
          .when(selected, (el) => el.child(this.card(t, selected))),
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
    const projects = this.feed.documents.length;
    return h_flex()
      .id("good-vibes-header")
      .h(42)
      .flex_none()
      .px(14)
      .gap(8)
      .items_center()
      .border_b(1)
      .border_color(t.border)
      .child(div().font_semibold().child("good-vibes"))
      .child(
        div()
          .text_size(11)
          .text_color(t.dim)
          .child(
            this.feed.loading
              ? "refreshing…"
              : `${count} change${count === 1 ? "" : "s"}${projects > 1 ? ` · ${projects} projects` : ""}`,
          ),
      );
  }

  list(t, rows) {
    const cards = [];
    let project = null;
    for (const row of rows) {
      if (rows.length > 1 && row.project !== project) {
        project = row.project;
        cards.push(
          h_flex()
            .id(`good-vibes-project-${cards.length}`)
            .h(24)
            .flex_none()
            .px(4)
            .items_center()
            .text_size(10.5)
            .text_color(t.dim)
            .child(projectName(project)),
        );
      }
      cards.push(this.row(t, row, cards.length));
    }
    if (cards.length) return cards;
    return [
      div()
        .p(8)
        .text_size(12)
        .text_color(t.dim)
        .child(this.feed.loading ? "Loading changes…" : "No active changes"),
    ];
  }

  row(t, { key, change }, index) {
    const run = change.run;
    const done = Number(change.tasks_done) || 0;
    const total = Number(change.tasks_total) || 0;
    return v_flex()
      .id(`good-vibes-change-${index}`)
      .flex_none()
      .px(8)
      .py(6)
      .gap(4)
      .rounded(7)
      .cursor_pointer()
      .when(key === this.selected, (el) => el.bg(t.selected))
      .when(key !== this.selected, (el) => el.hover((s) => s.bg(t.hover)))
      .on_click((_e, cx) => {
        this.selected = key;
        cx.notify();
      })
      .child(
        h_flex()
          .gap(6)
          .items_center()
          .child(
            h_flex()
              .flex_1()
              .min_w(0)
              .gap(6)
              .items_center()
              .child(div().font_semibold().truncate().child(change.slug))
              .when(Boolean(run), (el) =>
                el.child(
                  div()
                    .flex_none()
                    .text_size(10)
                    .text_color(runTone(t, run.status))
                    .child(runLabel(run)),
                ),
              ),
          )
          .child(
            div()
              .flex_none()
              .text_size(10.5)
              .text_color(changeTone(t, change.status))
              .child(changeLabel(change)),
          ),
      )
      .when(Boolean(change.title), (el) =>
        el.child(div().text_size(11.5).text_color(t.muted).truncate().child(change.title)),
      )
      .child(
        h_flex()
          .gap(7)
          .items_center()
          .child(progress(t, done, total))
          .child(
            div()
              .flex_none()
              .text_size(10.5)
              .text_color(t.dim)
              .child(total ? `${done}/${total}` : "no tasks"),
          ),
      )
      .when(Boolean(change.error), (el) =>
        el.child(div().text_size(10.5).text_color(t.ansi1).truncate().child(change.error)),
      );
  }

  card(t, { change }) {
    const run = change.run;
    const tree = run ? worktreeButton(run) : null;
    return v_flex()
      .id("good-vibes-run-card")
      .flex_none()
      .mt(4)
      .p(10)
      .gap(6)
      .rounded(8)
      .border_1()
      .border_color(t.border)
      .bg(t.raised)
      .child(
        h_flex()
          .items_center()
          .justify_between()
          .child(div().font_semibold().child(run ? "Run" : "No run"))
          .when(Boolean(run), (el) =>
            el.child(
              h_flex()
                .flex_none()
                .px(6)
                .py(1)
                .rounded(4)
                .bg(t.background)
                .text_size(10.5)
                .text_color(runTone(t, run.status))
                .child(runLabel(run)),
            ),
          ),
      )
      .when(!run, (el) =>
        el
          .child(div().text_size(11.5).text_color(t.muted).child("This change has not started yet."))
          .when(Boolean(change.accepted) && change.status === "designed", (child) =>
            child.child(div().text_size(11).text_color(t.dim).child("Ready to run.")),
          )
          .when(!change.accepted && change.status === "proposed", (child) =>
            child.child(div().text_size(11).text_color(t.dim).child("Waiting for a person to accept it.")),
          ),
      )
      .when(Boolean(run), (el) => el.children(this.runDetails(t, run)))
      .when(Boolean(run) && Boolean(run?.roles?.length), (el) => el.children(this.teamRows(t, run)))
      .when(Boolean(tree), (el) => el.child(tree))
      .children(runButtons(change, run));
  }

  /** One row per agent role, joined to its live terminal by run and role. */
  teamRows(t, run) {
    const live = (terminals() ?? []).filter((terminal) => terminal?.state !== "finished");
    const pinned = new Set(
      (agents() ?? []).filter((agent) => agent.pinned).map((agent) => agent.address),
    );
    const groups = new Map();
    for (const role of run.roles ?? []) {
      const team = role.team || "";
      if (!groups.has(team)) groups.set(team, []);
      groups.get(team).push(role);
    }

    const nodes = [div().mt(2).text_size(10.5).text_color(t.dim).child("Team")];
    const order = [];
    const teams = [...groups.keys()].sort((a, b) => teamRank(a) - teamRank(b));
    for (const team of teams) {
      if (teams.length > 1 || team) {
        nodes.push(
          div()
            .mt(2)
            .flex_none()
            .text_size(10)
            .text_color(t.dim)
            .child(teamLabel(team)),
        );
      }
      for (const role of groups.get(team)) {
        const terminal = matchTerminal(live, run.id, role);
        if (terminal) order.push(terminal.address);
        nodes.push(this.teamRow(t, run, role, terminal, pinned.has(terminal?.address)));
      }
    }
    if (order.length && panelFocused(this.pane)) setAgentOrder(order);
    return nodes;
  }

  teamRow(t, run, role, terminal, pinned) {
    const status = terminalStatus(terminal);
    const blocked = status === "blocked" || Boolean(run.pending && run.pending === role.role);
    const id = `${role.team || "team"}-${role.role}`;
    const meta = [role.harness, role.model].filter(Boolean).join(" · ") || "—";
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
          .child(div().size(6).rounded(3).bg(statusTone(t, status)))
          .child(
            div()
              .text_size(9)
              .text_color(statusTone(t, status))
              .child(status ?? "not running"),
          ),
      )
      .when(Boolean(terminal), (el) =>
        el.child(
          h_flex()
            .id(`good-vibes-pin-${id}`)
            .h(20)
            .px(5)
            .flex_none()
            .items_center()
            .rounded(4)
            .border_1()
            .border_color(t.border)
            .text_size(9)
            .text_color(pinned ? t.accent : t.muted)
            .cursor_pointer()
            .hover((s) => s.bg(t.hover).text_color(t.foreground))
            .on_click((_e, cx) => {
              cx.stop_propagation();
              runCommand("terminal.pin", { terminal: terminal.address, pinned: !pinned });
            })
            .child(pinned ? "pinned" : "pin"),
        ),
      );
  }

  runDetails(t, run) {
    const details = [];
    const phase = run.phase_name || (run.phase ? `Phase ${run.phase}` : "");
    const task = run.task_text || (run.task ? `Task ${run.task}` : "");
    if (phase || task) {
      details.push(
        v_flex()
          .gap(2)
          .child(div().text_size(11.5).text_color(t.foreground).truncate().child(phase || "—"))
          .when(Boolean(task), (el) =>
            el.child(div().text_size(11).text_color(t.muted).truncate().child(task)),
          ),
      );
    }
    const line = [];
    if (run.round) line.push(`round ${run.round}${run.max_rounds ? `/${run.max_rounds}` : ""}`);
    if (run.elapsed_seconds) line.push(elapsed(run.elapsed_seconds));
    if (run.cost_usd != null) line.push(`$${run.cost_usd.toFixed(2)}`);
    if (line.length) {
      details.push(div().text_size(10.5).text_color(t.dim).child(line.join(" · ")));
    }
    if (run.verify) {
      details.push(
        div()
          .text_size(10.5)
          .text_color(/^failed/i.test(run.verify) ? t.blocked : t.done)
          .child(`verify ${run.verify}`),
      );
    }
    if (run.review) {
      details.push(
        div()
          .text_size(10.5)
          .text_color(reviewTone(t, run.review.verdict))
          .child(
            `review ${run.review.verdict || "unreadable"}` +
              ` · ${plural(run.review.blockers, "blocker", "blockers")}` +
              ` · ${plural(run.review.nits, "nit", "nits")}` +
              (run.review.reviewer ? ` · ${run.review.reviewer}` : ""),
          ),
      );
    }
    if ((run.status === "stopped" || run.status === "failed") && run.stop_reason) {
      details.push(div().text_size(11).text_color(t.blocked).child(`Stopped: ${run.stop_reason}`));
    }
    if (run.status === "done") {
      details.push(div().text_size(11).text_color(t.done).child("Run finished."));
    }
    if (run.branch) {
      details.push(div().text_size(10.5).text_color(t.dim).truncate().child(run.branch));
    }
    return details;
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

function roleLabel(role) {
  if (role === "worker") return "Worker";
  const reviewer = /^reviewer-(\d+)$/.exec(role ?? "");
  if (reviewer) return `Reviewer ${reviewer[1]}`;
  return role || "Agent";
}

function teamRank(team) {
  const match = /^p(\d+)$/.exec(team ?? "");
  if (match) return Number(match[1]);
  return team ? Number.MAX_SAFE_INTEGER : -1;
}

function teamLabel(team) {
  const match = /^p(\d+)$/.exec(team ?? "");
  return match ? `Phase ${match[1]}` : team || "Team";
}

function projectName(path) {
  return path.replace(/\/+$/, "").split(/[\\/]/).pop() || path;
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

function elapsed(seconds) {
  const total = Math.max(0, Math.round(Number(seconds) || 0));
  if (total < 60) return `${total}s`;
  const minutes = Math.floor(total / 60);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  return `${hours}h ${minutes % 60}m`;
}
