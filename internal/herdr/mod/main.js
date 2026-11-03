// One mod, two views: the panel when no file is given, the document viewer
// when the app opens the mod with { file }. Later phases fill in the modules
// this wires together.
import { View } from "gpui-kit";
import { props } from "herdr";
import Panel from "./panel.js";
import Document from "./document.js";
import { syncSpaces } from "./spaces.js";

export default class GoodVibes extends View {
  init(p, cx) {
    const pr = props() ?? p ?? {};
    this.panel = !pr.file;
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
