package tui

// KeyHelp is one key binding in the reference tables that the commands
// reference prints. The dashboard and landing screens read their keys directly;
// this list is the one place the docs and the help text agree on.
type KeyHelp struct {
	Key    string
	Action string
}

// DashboardKeys lists the keys the live dashboard accepts outside the hosted
// Herdr layout. The hosted layout keeps only the Event Log toggle, its escape,
// and quit.
var DashboardKeys = []KeyHelp{
	{"v", "Toggles Overview Mode and Focus Mode"},
	{
		"l",
		"Swaps the primary status view for the full Event Log and back; " +
			"ignored in Focus Mode",
	},
	{
		"s",
		"Swaps the primary status view for the full Cost & Stats breakdown and back; " +
			"ignored in Focus Mode",
	},
	{"1-9", "Pins that agent to the Live Inspector and marks it `[PINNED]` without leaving Overview Mode"},
	{"f", "Resumes auto-follow (`★ following`) and returns the pane to the newest line"},
	{"esc", "Returns to Overview Mode, closes the Event Log, and resumes auto-follow"},
	{"j / Down", "Scrolls the Live Inspector toward newer output (in both Overview and Focus Mode)"},
	{"k / Up", "Scrolls the Live Inspector toward older output (in both Overview and Focus Mode)"},
	{"a", "Attaches to the focused agent's harness session when the runner offers one"},
	{"q / ctrl+c", "Stops the run and quits"},
}

// LandingKeys lists the ready landing screen's keys. The menu offers only the
// actions the current branch supports, so a key may not appear in one session.
var LandingKeys = []KeyHelp{
	{"m", "Merges the branch into the current checkout and stays on it"},
	{"c", "Switches the main checkout to the branch"},
	{"s", "Signs every commit on the branch, when the branch is unsigned and has checkpoints to replay"},
	{"o", "Pushes the run branch and opens or updates a pull request (draft by default)"},
	{"b / esc", "Keeps the work on the branch and prints the `commit` command"},
	{"p", "Cycles `task` -> `phase` -> `squash` and replays the branch"},
	{"↑ / ↓, enter", "Moves and chooses"},
}

// LandingRecoveryKeys lists the keys the landing screen offers when a file
// blocks the landing.
var LandingRecoveryKeys = []KeyHelp{
	{"o", "Backs up stale files in `changes/<slug>/` to `main-backup` and retries"},
	{"s", "Stashes the conflicting local files, lands the branch, and pops the stash"},
	{"c", "Switches to the branch instead, after a merge conflict"},
	{"r", "Re-checks the working tree after a manual fix"},
	{"b / esc", "Keeps the branch and leaves the tree alone"},
}
