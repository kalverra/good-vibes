package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/herdr"
)

// herdrSetupQuestion is the one-time offer implement prints inside the app.
const herdrSetupQuestion = "Set up good-vibes for the Herdr app? " +
	"It adds a run panel and runs agents as Herdr sub-agents."

func (c *command) herdrCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "herdr",
		Short: "Set up the Herdr desktop app",
		Long: "Installs or removes the good-vibes mod for the Herdr desktop app and records\n" +
			"the choice in herdr.app. Both commands work outside the app too.",
		Example: `good-vibes herdr setup
good-vibes herdr setup --force
good-vibes herdr remove`,
	}
	cmd.AddCommand(c.herdrSetupCmd(), c.herdrRemoveCmd())
	return cmd
}

func (c *command) herdrSetupCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Install or refresh the good-vibes mod",
		Long: "Writes the bundled mod to the Herdr app's mods folder, checks it with\n" +
			"herdr-app when that binary is on PATH, and sets herdr.app = \"on\" in the\n" +
			"user config. An edited mod is kept unless --force is set.",
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return c.applyHerdrSetup(force, false)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "replace a mod that was edited by hand")
	return cmd
}

func (c *command) herdrRemoveCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "remove",
		Short: "Remove the good-vibes mod",
		Long: "Deletes the mod folder and sets herdr.app = \"off\" in the user config. A mod\n" +
			"edited by hand is kept unless --force is set.",
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			state, err := herdr.State()
			if err != nil {
				return err
			}
			if state == herdr.StateMissing {
				writef(c.app.Stdout, "the good-vibes mod is not installed\n")
			} else {
				if err := herdr.Remove(force); err != nil {
					return err
				}
				dir, err := herdr.ModDir()
				if err != nil {
					return err
				}
				writef(c.app.Stdout, "removed  %s\n", dir)
			}
			if warning, err := herdr.RemovePrograms(); err != nil {
				return err
			} else if warning != "" {
				c.warnHerdr("%s", warning)
			}
			return c.setHerdrApp(config.HerdrAppOff)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "remove a mod that was edited by hand")
	return cmd
}

// applyHerdrSetup installs the mod, checks it, and records the choice. It is
// shared by `herdr setup` and the implement offer. The offer tolerates a
// failed check so a broken app never costs a person their remembered yes.
func (c *command) applyHerdrSetup(force, tolerateCheckFailure bool) error {
	if err := herdr.Install(c.app.Version, force); err != nil {
		return err
	}
	dir, err := herdr.ModDir()
	if err != nil {
		return err
	}
	writef(c.app.Stdout, "installed  %s\n", dir)
	if warning, err := herdr.MergePrograms(); err != nil {
		return err
	} else if warning != "" {
		c.warnHerdr("%s", warning)
	}
	note, err := herdr.Check()
	if err != nil {
		if !tolerateCheckFailure {
			return err
		}
		c.warnHerdr("%v", err)
	} else {
		writef(c.app.Stdout, "%s\n", note)
	}
	return c.setHerdrApp(config.HerdrAppOn)
}

// maybeOfferHerdrSetup offers the native Herdr app setup once when implement
// runs inside the app. It runs before the start screen, updates cfg so a yes
// takes effect on this run's auto runner, and never fails a run: a mod problem
// prints a warning and the run continues.
func (c *command) maybeOfferHerdrSetup(cfg *config.Config) {
	if herdr.Detect(c.app.Environ).Kind != herdr.TargetCore {
		return
	}
	state, err := herdr.State()
	if err != nil {
		c.warnHerdr("check the good-vibes mod: %v", err)
		return
	}
	switch cfg.Herdr.App {
	case config.HerdrAppOff:
		return
	case config.HerdrAppOn:
		c.keepHerdrMod(state)
	case config.HerdrAppAsk:
		c.offerHerdrSetup(cfg, state)
	}
}

// keepHerdrMod refreshes a missing or outdated mod without asking. A mod edited
// by hand is left alone with a warning, so a run never loses a person's edits.
func (c *command) keepHerdrMod(state herdr.ModState) {
	switch state {
	case herdr.StateCurrent:
		return
	case herdr.StateEdited:
		dir, err := herdr.ModDir()
		if err != nil {
			c.warnHerdr("find the good-vibes mod folder: %v", err)
			return
		}
		c.warnHerdr(
			"the good-vibes mod at %s was edited; leaving it alone. Run `good-vibes herdr setup --force` to replace it.",
			dir,
		)
		return
	}
	if err := herdr.Install(c.app.Version, false); err != nil {
		c.warnHerdr("refresh the good-vibes mod: %v", err)
		return
	}
	dir, err := herdr.ModDir()
	if err != nil {
		c.warnHerdr("find the good-vibes mod folder: %v", err)
		return
	}
	verb := "refreshed"
	if state == herdr.StateMissing {
		verb = "installed"
	}
	writef(c.app.Stdout, "%s  %s\n", verb, dir)
}

// offerHerdrSetup asks once whether to set up the app. Without a terminal it
// prints the command to run later. No is remembered so the offer does not
// repeat. The answer updates cfg so the auto runner sees it this run.
func (c *command) offerHerdrSetup(cfg *config.Config, state herdr.ModState) {
	if state == herdr.StateCurrent {
		return
	}
	if !c.canAsk() {
		writef(c.app.Stdout, "Run `good-vibes herdr setup` to add the good-vibes panel to the Herdr app later.\n")
		return
	}
	ok, err := c.ask(herdrSetupQuestion)
	if err != nil {
		c.warnHerdr("ask about the Herdr app setup: %v", err)
		return
	}
	if !ok {
		if err := c.setHerdrApp(config.HerdrAppOff); err != nil {
			c.warnHerdr("%v", err)
			return
		}
		cfg.Herdr.App = config.HerdrAppOff
		return
	}
	if err := c.applyHerdrSetup(false, true); err != nil {
		c.warnHerdr("set up the Herdr app: %v", err)
		return
	}
	cfg.Herdr.App = config.HerdrAppOn
}

// canAsk reports whether a yes/no question has somewhere to go. Tests inject
// Ask; otherwise both streams must be terminals.
func (c *command) canAsk() bool {
	return c.app.Ask != nil || (isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout))
}

// ask asks a yes/no question and returns the answer. Empty input means yes.
func (c *command) ask(question string) (bool, error) {
	if c.app.Ask != nil {
		return c.app.Ask(question)
	}
	reader := bufio.NewReader(c.app.Stdin)
	for {
		writef(c.app.Stdout, "%s [Y/n] ", question)
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return false, err
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		if errors.Is(err, io.EOF) && answer == "" {
			return false, errors.New("no answer")
		}
		switch answer {
		case "", "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		if errors.Is(err, io.EOF) {
			return false, errors.New("no answer")
		}
	}
}

// warnHerdr prints a mod problem without stopping the run.
func (c *command) warnHerdr(format string, args ...any) {
	writef(c.app.Stderr, "herdr: "+format+"\n", args...)
}

// setHerdrApp records the Herdr app choice in the user config.
func (c *command) setHerdrApp(value string) error {
	path, err := c.userConfigPath()
	if err != nil {
		return err
	}
	if err := config.SetUserKey(path, "herdr.app", value); err != nil {
		return err
	}
	writef(c.app.Stdout, "set herdr.app = %q in %s\n", value, path)
	return nil
}

// userConfigPath returns the user config file commands read and write.
func (c *command) userConfigPath() (string, error) {
	if c.app.UserConfig != "" {
		return c.app.UserConfig, nil
	}
	path, err := config.DefaultUserPath()
	if err != nil {
		return "", fmt.Errorf("find user config: %w", err)
	}
	return path, nil
}
