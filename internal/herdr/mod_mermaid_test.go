package herdr_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/herdr"
)

// The Mermaid renderer runs under the Herdr app, which does not inherit the
// shell's PATH. These tests install the real mermaid.js, then run it under a
// stubbed Herdr API whose exec starts real processes with a minimal PATH, so a
// package-manager launcher that needs a second tool is reproduced for real.

const mermaidStubHerdr = `import { execFile } from "node:child_process";
import { promisify } from "node:util";

const run = promisify(execFile);
const state = { home: process.env.MOD_HOME, path: process.env.APP_PATH };

export function appHome() {
  return state.home;
}

export function settings() {
  return { dark: false };
}

export function window() {
  return {};
}

export async function exec(program, args, options) {
  try {
    const { stdout, stderr } = await run(program, args, {
      env: { ...process.env, PATH: state.path },
      timeout: options?.timeout,
    });
    return { code: 0, stdout, stderr };
  } catch (e) {
    return {
      code: typeof e.code === "number" ? e.code : 1,
      stdout: e.stdout ?? "",
      stderr: e.stderr ?? String(e),
    };
  }
}
`

const mermaidStubGPUI = `function element() {
  const proxy = new Proxy(
    {},
    {
      get() {
        return () => proxy;
      },
    },
  );
  return proxy;
}

export function div() {
  return element();
}

export function image() {
  return element();
}

export function v_flex() {
  return element();
}
`

const mermaidDriver = `import { Diagrams, splitMermaid } from "./mermaid.js";

// A backtick fence, built without one so this text stays a Go raw string.
const fence = String.fromCharCode(96).repeat(3);
const parts = splitMermaid(fence + "mermaid\ngraph TD\n  A --> B\n" + fence + "\n");
const diagram = new Diagrams();
const cx = { spawn: (task) => task(cx), notify() {} };
diagram.view(parts[0], 0, { border: 0, dim: 0, muted: 0, ansi1: 0 }, cx, 600);

for (let i = 0; i < 400; i++) {
  const d = [...diagram.cache.values()][0];
  if (d && d.state !== "loading") {
    console.log(JSON.stringify({ state: d.state, error: d.error ?? null, w: d.w ?? null }));
    process.exit(0);
  }
  await new Promise((done) => setTimeout(done, 25));
}
console.error("timed out waiting for the diagram");
process.exit(3);
`

// mermaidModule writes a throwaway node module root with stub Herdr packages,
// the given mermaid.js, and the diagram driver, then returns its path.
func mermaidModule(t *testing.T, mermaid string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile := func(name, content string) {
		target := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o750))
		//nolint:gosec // test module under this test's temp folder
		require.NoError(t, os.WriteFile(target, []byte(content), 0o600))
	}
	stub := func(name, source string) {
		writeFile(filepath.Join("node_modules", name, "package.json"),
			`{"name":"`+name+`","version":"1.0.0","type":"module","main":"index.js"}`)
		writeFile(filepath.Join("node_modules", name, "index.js"), source)
	}
	// gpui-base re-exports v_flex from its own package in the app; one stub
	// module keeps both import sites happy.
	stub("herdr", mermaidStubHerdr)
	stub("gpui-kit", mermaidStubGPUI)
	stub("gpui-base", mermaidStubGPUI)
	writeFile("mermaid.js", mermaid)
	writeFile("driver.mjs", mermaidDriver)
	return dir
}

// mermaidReport is what one diagram render ended in.
type mermaidReport struct {
	State string  `json:"state"`
	Error string  `json:"error"`
	W     float64 `json:"w"`
}

// runMermaidScenario renders one diagram under a minimal app PATH and returns
// the report. The captured PATH is what the installed mod carries.
func runMermaidScenario(t *testing.T, node, home, mermaid, appPath, log string) mermaidReport {
	t.Helper()
	dir := mermaidModule(t, mermaid)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, filepath.Join(dir, "driver.mjs")) //nolint:gosec // test harness
	cmd.Dir = dir
	cmd.Env = []string{"MOD_HOME=" + home, "APP_PATH=" + appPath, "MMDC_LOG=" + log}
	out, err := cmd.Output()
	require.NoError(t, err, "driver output: %s", out)
	var report mermaidReport
	require.NoError(t, json.Unmarshal(out, &report), string(out))
	return report
}

// rendererScript writes the fake renderer and the helper it calls by bare name,
// so the helper is only reachable through the captured PATH. Both write the
// renderer's arguments to MMDC_LOG and a PNG the mod can size.
func rendererScript(t *testing.T, bin string) string {
	t.Helper()
	renderer := filepath.Join(bin, "mmdc")
	script := []byte("#!/bin/sh\nhelper \"$@\"\n")
	//nolint:gosec // the fake renderer must be executable
	require.NoError(t, os.WriteFile(renderer, script, 0o755))
	helper := filepath.Join(bin, "helper")
	//nolint:gosec // the fake helper must be executable
	require.NoError(t, os.WriteFile(helper, []byte(`#!/bin/sh
printf '%s\n' "$@" > "$MMDC_LOG"
out=
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out=$2; shift 2 ;;
    *) shift ;;
  esac
done
printf '\211PNG\r\n\032\n\000\000\000\015IHDR\000\000\000\001\000\000\000\002' > "$out"
`), 0o755))
	return renderer
}

func TestInstalledMermaidRunsCapturedRenderer(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH; the mod's renderer invocation needs it")
	}
	home := filepath.Join(t.TempDir(), "app $home;x")
	t.Setenv("HERDR_APP_HOME", home)
	bin := t.TempDir()
	renderer := rendererScript(t, bin)
	toolPath := bin + string(os.PathListSeparator) + "/usr/bin:/bin"
	t.Setenv("PATH", toolPath)
	require.NoError(t, herdr.Install("0.1.0", false))
	modFile := filepath.Join(home, "mods", herdr.ModName, "mermaid.js")
	installed, err := os.ReadFile(modFile) //nolint:gosec // the folder is this test's temp home
	require.NoError(t, err)
	require.Contains(t, string(installed), `const MMDC = "`+renderer+`";`)

	log := filepath.Join(t.TempDir(), "args.log")
	report := runMermaidScenario(t, node, home, string(installed), "/usr/bin:/bin", log)

	require.Equal(t, "ready", report.State, report.Error)
	args, err := os.ReadFile(log) //nolint:gosec // temp folder
	require.NoError(t, err, "the helper only runs when the captured PATH is exported")
	lines := strings.Split(strings.TrimSpace(string(args)), "\n")
	require.Len(t, lines, 12)
	assert.Equal(t, "-p", lines[0])
	assert.Equal(t, "-i", lines[2])
	assert.Contains(t, lines[3], "app $home;x", "arguments with spaces and metacharacters stay whole")
	assert.Equal(t, "-o", lines[4])
	assert.Contains(t, lines[5], "app $home;x")
	assert.Equal(t, "-t", lines[10])
	assert.Equal(t, "default", lines[11])
}

func TestInstalledMermaidFallsBackWithoutRenderer(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH; the mod's renderer invocation needs it")
	}
	home := filepath.Join(t.TempDir(), "app home")
	t.Setenv("HERDR_APP_HOME", home)
	t.Setenv("PATH", t.TempDir())
	require.NoError(t, herdr.Install("0.1.0", false))
	modFile := filepath.Join(home, "mods", herdr.ModName, "mermaid.js")
	installed, err := os.ReadFile(modFile) //nolint:gosec // the folder is this test's temp home
	require.NoError(t, err)
	require.Contains(t, string(installed), `const MMDC = "mmdc";`)

	// Setup found no renderer, so the app's PATH supplies the bare name.
	bin := t.TempDir()
	rendererScript(t, bin)
	log := filepath.Join(t.TempDir(), "args.log")
	report := runMermaidScenario(t, node, home, string(installed),
		bin+string(os.PathListSeparator)+"/usr/bin:/bin", log)

	require.Equal(t, "ready", report.State, report.Error)
	_, err = os.Stat(log)
	require.NoError(t, err, "the bare renderer ran through the app's PATH")
}
