// One mod, two views: the panel when no file is given, the document viewer
// when the app opens the mod with { file }. Later phases fill in the modules
// this wires together.
import { View } from "gpui-kit";
import { props, shared, setShared } from "herdr";
import Panel from "./panel.js";
import Document from "./document.js";
import { syncSpaces } from "./spaces.js";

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

export default class GoodVibes extends View {
  init(p, cx) {
    const pr = props() ?? p ?? {};
    this.panel = !pr.file;
    if (this.panel) claimPanel();
    this.view = this.panel ? new Panel() : new Document();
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
