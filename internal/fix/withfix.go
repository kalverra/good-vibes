package fix

import (
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
)

// builtinFixCheck is the name of the gate's built-in fixing check. The gv-
// prefix keeps it off a project's own check called fix, such as `eslint --fix`.
const builtinFixCheck = "gv-fix"

// WithFix prepends the built-in gv-fix check to a gate config. A turn runs the
// fast form so it stays quick; the final gate runs the full form, which also
// regenerates marked regions before its reading checks. An empty final gate
// stays empty, because the wrapper must never turn an off gate on.
//
// A project that configures its own gv-fix check keeps it and gets no built-in.
// AutoFix is read from the passed gate, so implement.verify.auto_fix turns the
// step off and a final gate may also turn it off on its own.
func WithFix(cfg config.VerifyConfig, docs config.DocsConfig, change string, final bool) config.VerifyConfig {
	if !cfg.AutoFix {
		return cfg
	}
	for _, check := range cfg.Checks {
		if check.Name == builtinFixCheck {
			return cfg
		}
	}
	if final && cfg.Empty() {
		return cfg
	}
	run := "good-vibes fix --fast --no-checks"
	if final {
		run = "good-vibes fix --no-checks"
	}
	checks := make([]config.CheckConfig, 0, len(cfg.Checks)+1)
	checks = append(checks, config.CheckConfig{
		Name:  builtinFixCheck,
		Run:   run,
		Fix:   true,
		Paths: fixPaths(docs, change),
	})
	checks = append(checks, cfg.Checks...)
	cfg.Checks = checks
	return cfg
}

// fixPaths lists the files a fix run may write or read. A changed docs file,
// change document, or config file is enough to run the step; anything else
// skips it.
func fixPaths(docs config.DocsConfig, change string) []string {
	paths := make([]string, 0, 5)
	if root := strings.Trim(docs.Root, "/"); root != "" {
		paths = append(paths, root+"/**")
	}
	if folder := strings.Trim(change, "/"); folder != "" {
		paths = append(paths, folder+"/**")
	}
	paths = append(paths, "**/*.md", "rumdl.toml", "good-vibes.toml")
	return paths
}
