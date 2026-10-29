package templates

// Hook manager names that `good-vibes hooks print` can emit.
const (
	HookLefthook  = "lefthook"
	HookPreCommit = "pre-commit"
	HookHusky     = "husky"
)

// hookFiles maps a hook manager to its embedded snippet.
var hookFiles = map[string]string{
	HookLefthook:  "hooks/lefthook.yml",
	HookPreCommit: "hooks/pre-commit.yaml",
	HookHusky:     "hooks/husky.sh",
}

// HookNames lists the hook managers in print order.
func HookNames() []string {
	return []string{HookLefthook, HookPreCommit, HookHusky}
}

// HookFile returns the embedded path of one hook snippet.
func HookFile(name string) (string, bool) {
	file, ok := hookFiles[name]
	return file, ok
}
