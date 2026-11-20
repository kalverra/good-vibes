package change

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/markdown"
)

// docsPrefix marks a task that updates docs.
const docsPrefix = "docs:"

// Todo is the parsed task list from a design's task section.
type Todo struct {
	Phases []Phase
	// Effort is the design's raw rating from an `Effort:` line under `## TODO`.
	Effort Effort
	// EffortReason is the text after the design's level.
	EffortReason string
	// EffortLine is where the design's rating line sits in the body.
	EffortLine int
	// DesignRatingLines records line numbers where `Complexity:` or `Risk:`
	// appeared under `## TODO` before Phase 1, which `check` rejects.
	DesignRatingLines []int
}

// Phase is one ordered group of tasks.
type Phase struct {
	Name string
	// Group is the parallel group named by a `Parallel: <name>` line under the
	// heading. It is empty when the phase runs on its own.
	Group string
	// Effort is the phase's raw rating. It is empty when the phase inherits
	// the design's rating.
	Effort Effort
	// EffortReason is the text after the phase's level.
	EffortReason string
	// EffortLine is where the phase's rating line sits in the body.
	EffortLine int
	// Complexity is the phase's raw complexity rating.
	Complexity Level
	// ComplexityReason is the text after the phase's complexity level.
	ComplexityReason string
	// ComplexityLine is where the phase's complexity line sits in the body.
	ComplexityLine int
	// Risk is the phase's raw risk rating.
	Risk Level
	// RiskReason is the text after the phase's risk level.
	RiskReason string
	// RiskLine is where the phase's risk line sits in the body.
	RiskLine int
	// Number is the phase's 1-based position in the TODO, not the number
	// written in its heading. Handoffs use it for their file name.
	Number int
	Line   int
	Tasks  []Task
}

// Group is a set of phases that a design marks to run in parallel.
type Group struct {
	Name   string
	Phases []Phase
}

// Task is one checkbox line.
type Task struct {
	Text string
	Line int
	Done bool
}

// ParseTodo reads the `## TODO` section of a design body. `###` headings start
// phases, checkbox lines are tasks, and fences and prose are ignored. Indented
// lines directly under a task continue it, so a task the Markdown formatter
// wrapped is read in full.
func ParseTodo(body string) (*Todo, error) {
	todo := &Todo{}
	found := false
	inTodo := false
	inFence := false
	// current is the task that indented lines continue. It is nil after any
	// line that cannot continue a task.
	var current *Task
	for i, raw := range strings.Split(body, "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			current = nil
			continue
		}
		if inFence {
			continue
		}
		if level, text, ok := markdown.ParseHeading(line); ok {
			current = nil
			switch {
			case level == 2 && strings.EqualFold(text, "TODO"):
				found = true
				inTodo = true
			case level <= 2:
				inTodo = false
			case level == 3 && inTodo:
				todo.Phases = append(todo.Phases, Phase{Name: text, Number: len(todo.Phases) + 1, Line: i + 1})
			}
			continue
		}
		if !inTodo {
			current = nil
			continue
		}
		if !isIndented(line) {
			if len(todo.Phases) == 0 {
				if level, reason, ok := parseEffortLine(trimmed); ok {
					todo.Effort = level
					todo.EffortReason = reason
					todo.EffortLine = i + 1
					current = nil
					continue
				}
				if _, _, ok := parseRatingLine(trimmed, "complexity:"); ok {
					todo.DesignRatingLines = append(todo.DesignRatingLines, i+1)
					current = nil
					continue
				}
				if _, _, ok := parseRatingLine(trimmed, "risk:"); ok {
					todo.DesignRatingLines = append(todo.DesignRatingLines, i+1)
					current = nil
					continue
				}
			} else {
				phase := &todo.Phases[len(todo.Phases)-1]
				if len(phase.Tasks) == 0 {
					if name, ok := parseParallel(trimmed); ok {
						phase.Group = name
						current = nil
						continue
					}
					if level, reason, ok := parseEffortLine(trimmed); ok {
						phase.Effort = level
						phase.EffortReason = reason
						phase.EffortLine = i + 1
						current = nil
						continue
					}
					if level, reason, ok := parseRatingLine(trimmed, "complexity:"); ok {
						phase.Complexity = level
						phase.ComplexityReason = reason
						phase.ComplexityLine = i + 1
						current = nil
						continue
					}
					if level, reason, ok := parseRatingLine(trimmed, "risk:"); ok {
						phase.Risk = level
						phase.RiskReason = reason
						phase.RiskLine = i + 1
						current = nil
						continue
					}
				}
			}
		}
		text, done, ok := parseTask(trimmed)
		if !ok {
			if current != nil && trimmed != "" && isIndented(line) {
				current.Text += " " + trimmed
			} else {
				current = nil
			}
			continue
		}
		if len(todo.Phases) == 0 {
			return nil, fmt.Errorf("TODO line %d: task outside a phase: %q", i+1, text)
		}
		phase := &todo.Phases[len(todo.Phases)-1]
		phase.Tasks = append(phase.Tasks, Task{Text: text, Line: i + 1, Done: done})
		current = &phase.Tasks[len(phase.Tasks)-1]
	}
	if !found {
		return nil, errors.New(`design has no "## TODO" section`)
	}
	return todo, nil
}

// isIndented reports whether a line starts with a space or a tab.
func isIndented(line string) bool {
	return line != "" && (line[0] == ' ' || line[0] == '\t')
}

// parseParallel reads a `Parallel: <name>` line. A line without a name is
// prose, not a group marker.
func parseParallel(line string) (string, bool) {
	const prefix = "parallel:"
	if len(line) < len(prefix) || !strings.EqualFold(line[:len(prefix)], prefix) {
		return "", false
	}
	name := strings.TrimSpace(line[len(prefix):])
	if name == "" {
		return "", false
	}
	return name, true
}

// parseTask reads a checkbox line such as "- [ ] Add the migration".
func parseTask(line string) (text string, done, ok bool) {
	if len(line) < 6 {
		return "", false, false
	}
	if (line[0] != '-' && line[0] != '*' && line[0] != '+') || line[1] != ' ' {
		return "", false, false
	}
	rest := line[2:]
	if !strings.HasPrefix(rest, "[") || len(rest) < 5 || rest[2] != ']' || rest[3] != ' ' {
		return "", false, false
	}
	switch rest[1] {
	case ' ':
	case 'x', 'X':
		done = true
	default:
		return "", false, false
	}
	text = strings.TrimSpace(rest[4:])
	if text == "" {
		return "", false, false
	}
	return text, done, true
}

// PhaseEffort is the phase's own rating, else the design's. It returns the raw
// level, so `check` can report an unknown one.
func (t *Todo) PhaseEffort(p Phase) Effort {
	if p.Effort != "" {
		return p.Effort
	}
	return t.Effort
}

// EffectiveEffort is the design's rating, else the proposal's. A design
// written after the proposal replaces the proposal's guess.
func EffectiveEffort(design *Todo, meta Meta) Effort {
	if design != nil && design.Effort != "" {
		return design.Effort
	}
	return meta.Effort
}

// Ratings returns the phase's own complexity and risk ratings with no fallback.
func (p Phase) Ratings() Ratings {
	return Ratings{
		Complexity: p.Complexity,
		Risk:       p.Risk,
	}
}

// MaxRatings computes the highest valid complexity and risk levels independently
// across all phases.
func (t *Todo) MaxRatings() Ratings {
	if t == nil {
		return Ratings{}
	}
	var out Ratings
	for _, phase := range t.Phases {
		out.Complexity = MaxLevel(out.Complexity, phase.Complexity)
		out.Risk = MaxLevel(out.Risk, phase.Risk)
	}
	return out
}

// EffectiveRatings uses Todo.MaxRatings per axis when any phase rates that
// axis, falling back to meta.Complexity or meta.Risk only when no phase rated
// that axis (or no design exists yet).
func EffectiveRatings(design *Todo, meta Meta) Ratings {
	out := design.MaxRatings()
	if out.Complexity == "" {
		out.Complexity = meta.Complexity
	}
	if out.Risk == "" {
		out.Risk = meta.Risk
	}
	return out
}

// Groups returns the parallel groups in the order their names first appear.
// A group collects every phase that carries its name; a valid group's phases
// are adjacent, which Validate enforces.
func (t *Todo) Groups() []Group {
	var groups []Group
	index := make(map[string]int)
	for _, phase := range t.Phases {
		if phase.Group == "" {
			continue
		}
		if position, ok := index[phase.Group]; ok {
			groups[position].Phases = append(groups[position].Phases, phase)
			continue
		}
		index[phase.Group] = len(groups)
		groups = append(groups, Group{Name: phase.Group, Phases: []Phase{phase}})
	}
	return groups
}

// Validate reports grammar problems: no phases, empty phases, a Docs task that
// says none without a reason, and malformed parallel groups. A Docs task is
// optional.
func (t *Todo) Validate() []string {
	var problems []string
	if len(t.Phases) == 0 {
		return []string{`TODO has no phases; add "### Phase 1: ..." headings`}
	}
	for _, phase := range t.Phases {
		if len(phase.Tasks) == 0 {
			problems = append(problems, fmt.Sprintf("phase %q has no tasks", phase.Name))
			continue
		}
		task, ok := phase.DocsTask()
		if !ok {
			continue
		}
		if problem := docsTaskProblem(task); problem != "" {
			problems = append(problems, fmt.Sprintf("phase %q: %s", phase.Name, problem))
		}
	}
	problems = append(problems, t.groupProblems()...)
	return problems
}

// groupProblems checks the parallel group rules: a group has at least two
// phases, and its phases are next to each other. A name reused for a second
// run of phases breaks the second rule, so it reports once.
func (t *Todo) groupProblems() []string {
	var problems []string
	for _, group := range t.Groups() {
		if len(group.Phases) < 2 {
			problems = append(problems, fmt.Sprintf(
				"parallel group %q needs at least two phases", group.Name))
		}
		for i := 1; i < len(group.Phases); i++ {
			if group.Phases[i].Number != group.Phases[i-1].Number+1 {
				problems = append(problems, fmt.Sprintf(
					"parallel group %q has phases that are not next to each other; "+
						"give each run of adjacent phases its own name", group.Name))
				break
			}
		}
	}
	return problems
}

// docsTaskProblem checks the text after "Docs:".
func docsTaskProblem(task Task) string {
	rest := strings.TrimSpace(task.Text[len("Docs:"):])
	if rest == "" {
		return `the "Docs:" task has no text`
	}
	if strings.HasPrefix(strings.ToLower(rest), "none") && !strings.Contains(rest, "(") {
		return `"Docs: none" needs a reason in parentheses`
	}
	return ""
}

// IsDocsNone reports whether a task is a "Docs: none (...)" marker that needs
// no agent turn.
func (t Task) IsDocsNone() bool {
	rest, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(t.Text)), docsPrefix)
	if !ok {
		return false
	}
	rest = strings.TrimSpace(rest)
	return strings.HasPrefix(rest, "none") && strings.Contains(rest, "(")
}

// DocsTask returns the phase's first Docs task.
func (p Phase) DocsTask() (Task, bool) {
	for _, task := range p.Tasks {
		if strings.HasPrefix(strings.ToLower(task.Text), docsPrefix) {
			return task, true
		}
	}
	return Task{}, false
}

// Counts returns completed and total tasks.
func (t *Todo) Counts() (done, total int) {
	for _, phase := range t.Phases {
		for _, task := range phase.Tasks {
			total++
			if task.Done {
				done++
			}
		}
	}
	return done, total
}

// Next returns the first unfinished task in phase order.
func (t *Todo) Next() (Phase, Task, bool) {
	for _, phase := range t.Phases {
		for _, task := range phase.Tasks {
			if !task.Done {
				return phase, task, true
			}
		}
	}
	return Phase{}, Task{}, false
}

// NormalizeTaskText collapses whitespace so an edited task can be matched to
// the task a run started with.
func NormalizeTaskText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// SetTaskDone rewrites one task's checkbox, matching the phase number and the
// normalized task text. It reports false when the task is not found.
func SetTaskDone(body string, phaseNumber int, taskText string, done bool) (string, bool, error) {
	todo, err := ParseTodo(body)
	if err != nil {
		return body, false, err
	}
	want := NormalizeTaskText(taskText)
	for _, phase := range todo.Phases {
		if phase.Number != phaseNumber {
			continue
		}
		for _, task := range phase.Tasks {
			if NormalizeTaskText(task.Text) != want {
				continue
			}
			if task.Done == done {
				return body, true, nil
			}
			lines := strings.Split(body, "\n")
			index := task.Line - 1
			if index < 0 || index >= len(lines) {
				return body, false, fmt.Errorf("task %q is outside the design body", task.Text)
			}
			rewritten, ok := rewriteCheckbox(lines[index], done)
			if !ok {
				return body, false, fmt.Errorf("line %d is not a checkbox: %q", task.Line, lines[index])
			}
			lines[index] = rewritten
			return strings.Join(lines, "\n"), true, nil
		}
	}
	return body, false, nil
}

// RevertTicks resets `## TODO` checkboxes that went from open to done and
// restores `## Reviews` to match before. It returns the new body and the texts
// it reverted. The binary owns ticking, so a worker that ticks a box or edits
// reviews gets it reset before verification.
func RevertTicks(before, after string) (string, []string, error) {
	previous, err := ParseTodo(before)
	if err != nil {
		return after, nil, err
	}
	current, err := ParseTodo(after)
	if err != nil {
		return after, nil, err
	}
	wasDone := make(map[string]bool)
	for _, phase := range previous.Phases {
		for _, task := range phase.Tasks {
			if task.Done {
				wasDone[taskKey(phase.Number, task.Text)] = true
			}
		}
	}
	lines := strings.Split(after, "\n")
	var reverted []string
	for _, phase := range current.Phases {
		for _, task := range phase.Tasks {
			if !task.Done || wasDone[taskKey(phase.Number, task.Text)] {
				continue
			}
			index := task.Line - 1
			if index < 0 || index >= len(lines) {
				continue
			}
			if rewritten, ok := rewriteCheckbox(lines[index], false); ok {
				lines[index] = rewritten
				reverted = append(reverted, task.Text)
			}
		}
	}
	body := after
	if len(reverted) > 0 {
		body = strings.Join(lines, "\n")
	}
	body, reviewReverted, err := RevertReviewTicks(before, body)
	if err != nil {
		return after, nil, err
	}
	reverted = append(reverted, reviewReverted...)
	if len(reverted) == 0 {
		return after, nil, nil
	}
	return body, reverted, nil
}

// taskKey identifies a task across two parses.
func taskKey(phase int, text string) string {
	return fmt.Sprintf("%d\x00%s", phase, NormalizeTaskText(text))
}

// rewriteCheckbox flips a task line's box. It only touches the box, so any
// trailing text survives.
func rewriteCheckbox(line string, done bool) (string, bool) {
	if done {
		before, after, ok := strings.Cut(line, "[ ]")
		if !ok {
			return line, false
		}
		return before + "[x]" + after, true
	}
	for _, mark := range []string{"[x]", "[X]"} {
		if before, after, ok := strings.Cut(line, mark); ok {
			return before + "[ ]" + after, true
		}
	}
	return line, false
}
