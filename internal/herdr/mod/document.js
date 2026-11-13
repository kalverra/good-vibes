// The Document view: one project file rendered as markdown in a pane beside
// the panel. The panel's Design, Handoff, and Review buttons open it with a
// { file } prop. A check pill opens its failed log with { file, plain }, which
// draws the log in a code block instead of reading it as markdown. The view
// reloads when the file's folder changes. A ```mermaid fence draws as a
// diagram: see mermaid.js.
import { View, div } from "gpui-kit";
import { h_flex, v_flex, TextView } from "gpui-base";
import { props, readTextFile, theme, watchFolder } from "herdr";
import { Diagrams, splitMermaid } from "./mermaid.js";

// MAX is the largest file this viewer reads. A huge file would stall a frame.
const MAX = 400000;

// stripFrontmatter drops the YAML block our documents start with. TextView has
// no frontmatter support, so it would draw the metadata as a rule and heading.
const stripFrontmatter = (text) =>
  text.replace(/^\uFEFF/, "").replace(/^---\r?\n[\s\S]*?\r?\n---\r?\n/, "");

export default class Document extends View {
  init(pr, cx) {
    this.file = pr?.file ?? props()?.file ?? "";
    this.plain = Boolean(pr?.plain ?? props()?.plain ?? false);
    this.text = null;
    this.parts = null;
    this.diagrams = new Diagrams();
    this.width = 400;
    this.error = this.file ? null : "No file to show";
    this.loading = Boolean(this.file);
    this.load(cx);
    this.watch(cx);
  }

  /** Reads the file once. A later read replaces the text in place. */
  load(cx) {
    const file = this.file;
    if (!file) return;
    cx.spawn(async (cx) => {
      try {
        const text = await readTextFile(file);
        if (this.file !== file) return;
        if (text === null) {
          this.text = null;
          this.parts = null;
          this.error = `${name(file)} is not there yet.`;
        } else if (text.includes("\0")) {
          this.text = null;
          this.parts = null;
          this.error = "Binary file · no text preview";
        } else {
          const shown = text.length > MAX ? `${text.slice(0, MAX)}\n… (file truncated)` : text;
          this.text = this.plain ? shown : stripFrontmatter(shown);
          // A plain log is one code block, so only a document has diagrams.
          this.parts = this.plain ? null : splitMermaid(this.text);
          this.diagrams.retry();
          this.error = null;
        }
      } catch (e) {
        if (this.file === file) {
          this.text = null;
          this.parts = null;
          this.error = String(e?.message ?? e);
        }
      } finally {
        if (this.file === file) {
          this.loading = false;
          cx.notify();
        }
      }
    });
  }

  /** Reloads whenever the file's folder changes. */
  watch(cx) {
    const file = this.file;
    const folder = parent(file);
    if (!folder) return;
    cx.spawn(async (cx) => {
      for (;;) {
        try {
          await watchFolder(folder);
        } catch {
          // The folder is gone; there is nothing left to watch.
          return;
        }
        if (this.file !== file) return;
        this.load(cx);
      }
    });
  }

  render(cx) {
    const t = theme();
    const parts = splitPath(this.file);
    return v_flex()
      .id("good-vibes-document")
      .on_size_change((size, cx) => {
        if (Math.abs(size.width - this.width) <= 1) return;
        this.width = size.width;
        cx.notify();
      })
      .size_full()
      .min_h(0)
      .bg(t.background)
      .text_color(t.foreground)
      .text_size(13)
      .child(
        h_flex()
          .id("good-vibes-document-header")
          .h(36)
          .flex_none()
          .px(12)
          .gap(8)
          .items_center()
          .border_b(1)
          .border_color(t.border)
          .child(div().font_semibold().truncate().child(parts.name || "Document"))
          .child(
            div()
              .flex_1()
              .min_w(0)
              .truncate()
              .text_size(10.5)
              .text_color(t.dim)
              .child(parts.folder),
          ),
      )
      .child(
        v_flex()
          .id("good-vibes-document-scroll")
          .flex_1()
          .min_h(0)
          .overflow_y_scrollbar()
          .px(16)
          .py(12)
          .when(this.text != null, (el) =>
            el.children(
              this.parts
                ? this.parts.map((part, i) =>
                    part.kind === "mermaid"
                      ? this.diagrams.view(part, i, t, cx, this.width - 40)
                      : markdown(`${this.file}-${i}`, part.text, this.parts.length > 1),
                  )
                : [markdown(this.file, this.plain ? codeBlock(this.text) : this.text)],
            ),
          )
          .when(this.text == null, (el) =>
            el.child(
              div()
                .text_size(12)
                .text_color(this.error ? t.ansi1 : t.dim)
                .child(this.error || (this.loading ? "Loading…" : "Nothing to show")),
            ),
          ),
      );
  }
}

// markdown draws one run of markdown text. A lone run scrolls itself inside the
// pane. One of several (the text around diagrams) takes its full height and
// never shrinks, so the pane scrolls and the diagrams cannot squeeze the text.
function markdown(id, text, inline = false) {
  const view = TextView.markdown(`good-vibes-document-${id}`, text)
    .w_full()
    .selectable(true)
    .text_size(13.5);
  return inline ? view.flex_none().scrollable(false) : view.scrollable(true);
}

// codeBlock wraps a plain log in a markdown fence long enough that the log
// cannot close it early. A failing check's output often holds backticks.
function codeBlock(text) {
  const runs = String(text ?? "").match(/`+/g) ?? [];
  const longest = runs.reduce((most, run) => Math.max(most, run.length), 0);
  const fence = "`".repeat(Math.max(3, longest + 1));
  return `${fence}\n${text}\n${fence}`;
}

/** The path's last component and the folder above it. */
function splitPath(path) {
  const parts = String(path ?? "").split(/[\\/]/);
  const name = parts.pop() || "";
  return { name, folder: parts.join("/") };
}

function name(path) {
  return splitPath(path).name || "This file";
}

function parent(path) {
  const at = Math.max(String(path ?? "").lastIndexOf("/"), String(path ?? "").lastIndexOf("\\"));
  return at > 0 ? String(path).slice(0, at) : "";
}
