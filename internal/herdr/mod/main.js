// One mod, two views: the panel when no file is given, and the document
// viewer when the app opens the mod with { file }. A pane an older mod opened
// with { board } draws a short notice instead.
import { View, div } from "gpui-kit";
import { h_flex } from "gpui-base";
import { props, run, setShared, shared, theme } from "herdr";
import Panel from "./panel.js";
import Document from "./document.js";
import { syncSpaces } from "./spaces.js";

const BOARDS = "good-vibes.boards";

// clearBoards drops the shared record older mod builds kept for the board.
function clearBoards() {
  if (shared(BOARDS) == null) return;
  setShared(BOARDS, null);
}

// claimPanel adds the mod to the tab bar's panel list once, so the bar can
// offer a toggle beside Files and GitHub. The layout still decides where the
// block sits; this only makes the panel a known choice.
function claimPanel() {
  if (shared("good-vibes.panel-claimed")) return;
  setShared("good-vibes.panel-claimed", true);
  const listed = shared("workspace.panels");
  const panels = Array.isArray(listed) ? listed : ["files", "changes"];
  if (!panels.includes("good-vibes")) setShared("workspace.panels", [...panels, "good-vibes"]);
}

// BoardNotice replaces a board pane a person still has in a tab. The panel and
// the run's own tab carry the agents and checks now, so the pane only explains
// and closes.
class BoardNotice extends View {
  init(p) {
    const pr = props() ?? p ?? {};
    this.pane = pr.pane ?? null;
  }

  render() {
    const t = theme();
    return h_flex()
      .size_full()
      .items_center()
      .justify_center()
      .gap(10)
      .p(12)
      .bg(t.background)
      .text_color(t.muted)
      .text_size(12)
      .child(div().child("The board is gone. The panel and the run tab show the run's agents and checks."))
      .child(
        h_flex()
          .h(22)
          .flex_none()
          .px(8)
          .items_center()
          .rounded(5)
          .border_1()
          .border_color(t.border)
          .text_size(10)
          .cursor_pointer()
          .hover((s) => s.bg(t.hover).text_color(t.foreground))
          .on_click(() => {
            if (this.pane) run("pane.close", { pane: this.pane });
            else run("pane.close");
          })
          .child(div().child("Close")),
      );
  }
}

export default class GoodVibes extends View {
  init(p, cx) {
    const pr = props() ?? p ?? {};
    this.notice = !pr.file && Boolean(pr.board);
    this.panel = !pr.file && !this.notice;
    if (this.panel) {
      claimPanel();
      clearBoards();
    }
    this.view = this.panel ? new Panel() : this.notice ? new BoardNotice() : new Document();
    this.view.init?.(pr, cx);
  }

  render(cx) {
    if (this.panel) syncSpaces(this.view.feed);
    return this.view.render(cx);
  }

  close(cx) {
    return this.view.close?.(cx);
  }
}
