// Mermaid diagrams for markdown views. TextView cannot draw them, so a view
// cuts the ```mermaid fences out of its text with splitMermaid, draws the
// prose with TextView, and hands each diagram to Diagrams.view.
//
// A diagram is rendered to PNG by mermaid-cli (`mmdc`) running in the system
// Chrome, using unified headless mode. The PNG is cached under the app's
// data/mermaid folder by source hash and light or dark theme, so an unchanged
// diagram never renders twice and other mods that share the folder reuse it.
// Without mmdc or a Chrome the view shows the error and the diagram's source.
//
// Setup, not render time, finds the renderer: `good-vibes herdr setup` looks up
// mmdc on the PATH of the shell that runs it, then pins the absolute renderer
// and that PATH in MMDC and MMDC_PATH below. Rerun setup after installing,
// upgrading, or moving mmdc, or after a package manager changes the PATH its
// shim needs. A setup run from a different PATH leaves the installed mod
// outdated until it runs again, and a machine with no mmdc at setup keeps the
// bare defaults and needs a rerun after the install.
import { div, image } from "gpui-kit";
import { v_flex } from "gpui-base";
import { appHome, exec, settings, window } from "herdr";

// DIR is the cache folder, relative to the app home so image() can load from it.
const DIR = "data/mermaid";

// MMDC is the renderer program. `good-vibes herdr setup` replaces it with the
// absolute path it found, because the app's environment often lacks the shell's
// PATH. Rerun setup when the renderer moves or upgrades.
const MMDC = "mmdc"; // @good-vibes-mmdc

// MMDC_PATH is the PATH captured at setup. A package-manager launcher often
// runs node through PATH, so the renderer can exist while its child lookup
// still fails. Empty means setup found no renderer and the bare name stays, so
// install mmdc and rerun setup. A PATH that differs from the captured one also
// makes setup see the installed mod as outdated, which is the refresh signal.
const MMDC_PATH = ""; // @good-vibes-mmdc-path

// SCALE is the PNG pixels per logical pixel (mmdc -s). It keeps text sharp.
const SCALE = 2;

// KEEP_DAYS is how long a cached diagram survives without being rewritten.
const KEEP_DAYS = 30;

// CHROME prints the first usable Chrome or Chromium, and fails when none is
// installed. mmdc then falls back to puppeteer's own download.
const CHROME =
  'for c in "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"' +
  ' "/Applications/Chromium.app/Contents/MacOS/Chromium" "$(command -v google-chrome)"' +
  ' "$(command -v chromium)" "$(command -v chromium-browser)"; do' +
  ' [ -n "$c" ] && [ -x "$c" ] && { printf %s "$c"; exit 0; }; done; exit 1';

// hashOf is a 53-bit string hash (cyrb53). Two diagrams colliding is a
// one-in-9-quadrillion event; the key only has to tell cached files apart.
function hashOf(text) {
  let h1 = 0xdeadbeef;
  let h2 = 0x41c6ce57;
  for (let i = 0; i < text.length; i++) {
    const c = text.charCodeAt(i);
    h1 = Math.imul(h1 ^ c, 2654435761);
    h2 = Math.imul(h2 ^ c, 1597334677);
  }
  h1 = Math.imul(h1 ^ (h1 >>> 16), 2246822507) ^ Math.imul(h2 ^ (h2 >>> 13), 3266489909);
  h2 = Math.imul(h2 ^ (h2 >>> 16), 2246822507) ^ Math.imul(h1 ^ (h1 >>> 13), 3266489909);
  return (4294967296 * (2097151 & h2) + (h1 >>> 0)).toString(36);
}

/**
 * Cuts markdown into `{ kind: "md", text }` and `{ kind: "mermaid", src, hash }`
 * parts. Only a top-level ```mermaid (or ~~~mermaid) fence becomes a diagram. A
 * fence of another language is skipped whole, so a mermaid example shown inside
 * a ```markdown block stays text.
 */
export function splitMermaid(text) {
  if (!/mermaid/i.test(text)) return [{ kind: "md", text }];
  const lines = text.split("\n");
  const parts = [];
  let buf = [];
  const flush = () => {
    if (buf.length) parts.push({ kind: "md", text: `${buf.join("\n")}\n` });
    buf = [];
  };
  for (let i = 0; i < lines.length; i++) {
    const open = /^ {0,3}(`{3,}|~{3,})\s*(\S*)/.exec(lines[i]);
    if (!open) {
      buf.push(lines[i]);
      continue;
    }
    const fence = open[1];
    const close = new RegExp(`^ {0,3}${fence[0]}{${fence.length},}\\s*$`);
    let j = i + 1;
    while (j < lines.length && !close.test(lines[j].replace(/\r$/, ""))) j++;
    if (open[2].toLowerCase() === "mermaid") {
      flush();
      const src = lines
        .slice(i + 1, j)
        .join("\n")
        .replace(/\r/g, "");
      parts.push({ kind: "mermaid", src, hash: hashOf(src) });
    } else {
      buf.push(...lines.slice(i, j + 1));
    }
    i = j;
  }
  flush();
  return parts;
}

// put writes a small file through the shell. The text travels as an argument,
// so it stays small: a diagram or a config.
function put(path, text) {
  return exec("sh", [
    "-c",
    'mkdir -p "$(dirname "$1")" && printf %s "$2" > "$1"',
    "put",
    path,
    text,
  ]);
}

// runMMDC renders one diagram. Without a PATH captured at setup it runs the
// renderer directly, as before. With one, it starts a fixed shell script and
// passes the PATH, the absolute renderer, and the renderer's arguments as
// positional parameters: nothing from the document or the environment is
// interpolated into the script text.
function runMMDC(args) {
  const timeout = 90000;
  if (!MMDC_PATH) return exec(MMDC, args, { timeout });
  return exec(
    "sh",
    [
      "-c",
      'PATH=$1; export PATH; shift; exec "$@"',
      "mmdc",
      MMDC_PATH,
      MMDC,
      ...args,
    ],
    { timeout },
  );
}

// openFile hands a path to the system's default viewer.
function openFile(path) {
  const platform = window()?.platform;
  const program = platform === "windows" ? "cmd" : platform === "linux" ? "xdg-open" : "open";
  const args = platform === "windows" ? ["/c", "start", "", path] : [path];
  exec(program, args).catch(() => {});
}

// pngSize reads a PNG's width and height from its header: big-endian u32s at
// bytes 16 and 20.
async function pngSize(path) {
  const od = await exec("od", ["-An", "-tu1", "-j16", "-N8", path]);
  const b = od.stdout.trim().split(/\s+/).map(Number);
  if (b.length !== 8 || b.some(Number.isNaN)) throw new Error("Could not read the rendered image");
  const u32 = (i) => ((b[i] << 24) | (b[i + 1] << 16) | (b[i + 2] << 8) | b[i + 3]) >>> 0;
  return { w: u32(0), h: u32(4) };
}

// explain turns a failed render into a short message for the error box.
function explain(error) {
  const text = String(error?.message ?? error);
  if (/mmdc/.test(text) && /not found|ENOENT|No such file/i.test(text)) {
    return "mmdc not found. Install: npm i -g @mermaid-js/mermaid-cli";
  }
  return text.split("\n").filter(Boolean).slice(0, 4).join("\n").slice(0, 400);
}

/**
 * Renders and shows diagrams for one view. Make one in `init`: it holds the
 * cache of this view's diagrams and the queue that renders them one at a time,
 * because each render starts a Chrome.
 */
export class Diagrams {
  constructor() {
    this.cache = new Map();
    this.chain = Promise.resolve();
    // Drop cached diagrams nobody has rewritten for a month.
    exec("find", [`${appHome()}/${DIR}`, "-type", "f", "-mtime", `+${KEEP_DAYS}`, "-delete"]).catch(
      () => {},
    );
  }

  /** Forgets failed renders, so a reload tries them again. */
  retry() {
    for (const [id, d] of this.cache) if (d.state === "error") this.cache.delete(id);
  }

  /**
   * The element for one diagram part: the image once rendered, a placeholder
   * while it renders, or the error with the source if it fails. `room` is the
   * width in logical pixels the image may use.
   */
  view(part, index, t, cx, room) {
    const dark = settings().dark === true;
    const id = `${part.hash}-${dark ? "d" : "l"}`;
    let d = this.cache.get(id);
    if (!d) {
      d = { state: "loading" };
      this.cache.set(id, d);
      this.render(part, id, dark, d, cx);
    }
    const key = `diagram-${index}-${id}`;
    const box = (...children) =>
      v_flex()
        .id(key)
        .flex_none()
        .gap(6)
        .p(10)
        .my(6)
        .rounded(8)
        .border_1()
        .border_color(t.border)
        .text_size(12)
        .children(children);
    if (d.state === "loading") return box(div().text_color(t.dim).child("Rendering diagram…"));
    if (d.state === "error") {
      return box(
        div().text_color(t.ansi1).child("Mermaid error"),
        div().text_color(t.muted).child(d.error),
        div().text_size(11).text_color(t.dim).child(part.src.split("\n").slice(0, 12).join("\n")),
      );
    }
    const w = Math.min(d.w / SCALE, Math.max(120, room));
    return v_flex()
      .id(key)
      .flex_none()
      .items_center()
      .py(8)
      .cursor_pointer()
      .on_click(() => openFile(d.path))
      .child(image(d.rel).flex_none().w(w).h((w * d.h) / d.w));
  }

  // render fills `d` once the PNG exists, then redraws the view.
  render(part, id, dark, d, cx) {
    cx.spawn(async (cx) => {
      const turn = this.chain;
      let release;
      this.chain = new Promise((done) => {
        release = done;
      });
      await turn;
      try {
        const dir = `${appHome()}/${DIR}`;
        const out = `${dir}/${id}.png`;
        const cached = await exec("sh", ["-c", '[ -s "$1" ]', "cached", out]);
        if (cached.code !== 0) {
          const chrome = await exec("sh", ["-c", CHROME]);
          const config = { headless: true };
          if (chrome.code === 0) config.executablePath = chrome.stdout.trim();
          await put(`${dir}/puppeteer.json`, JSON.stringify(config));
          await put(`${dir}/${id}.mmd`, part.src);
          const args = ["-p", `${dir}/puppeteer.json`, "-i", `${dir}/${id}.mmd`, "-o", out];
          args.push("-b", "transparent", "-s", String(SCALE), "-t", dark ? "dark" : "default");
          const r = await runMMDC(args);
          if (r.code !== 0) throw new Error((r.stderr || r.stdout || "mmdc failed").trim());
        }
        const size = await pngSize(out);
        Object.assign(d, size, { path: out, rel: `${DIR}/${id}.png`, state: "ready" });
      } catch (e) {
        d.error = explain(e);
        d.state = "error";
      } finally {
        release();
        cx.notify();
      }
    });
  }
}
