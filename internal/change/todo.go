package change

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/markdown"
)

// docsPrefix marks the doc task every phase needs.
const docsPrefix = "docs:"

// Todo is the parsed task list from a design's task section.
type Todo struct {
	Phases []Phase
}

// Phase is one ordered group of tasks.
type Phase struct {
	Name string
	// Number is the phase's 1-based position in the TODO, not the number
	// written in its heading. Handoffs use it for their file name.
	Number int
	Line   int
	Tasks  []Task
}

// Task is one checkbox line.
type Task struct {
	Text string
	Line int
	Done bool
}

// ParseTodo reads the `## TODO` section of a design body. `###` headings start
// phases, checkbox lines are tasks, and fences and prose are ignored.
func ParseTodo(body string) (*Todo, error) {
	todo := &Todo{}
	found := false
	inTodo := false
	inFence := false
	for i, raw := range strings.Split(body, "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if level, text, ok := markdown.ParseHeading(line); ok {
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
			continue
		}
		text, done, ok := parseTask(trimmed)
		if !ok {
			continue
		}
		if len(todo.Phases) == 0 {
			return nil, fmt.Errorf("TODO line %d: task outside a phase: %q", i+1, text)
		}
		phase := &todo.Phases[len(todo.Phases)-1]
		phase.Tasks = append(phase.Tasks, Task{Text: text, Line: i + 1, Done: done})
	}
	if !found {
		return nil, errors.New(`design has no "## TODO" section`)
	}
	return todo, nil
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

// Validate reports grammar problems: no phases, empty phases, missing Docs
// tasks, and a Docs task that says none without a reason.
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
			problems = append(problems, fmt.Sprintf(
				`phase %q needs a "Docs:" task, for example "Docs: update docs/reference/api.md" or "Docs: none (reason)"`,
				phase.Name,
			))
			continue
		}
		if problem := docsTaskProblem(task); problem != "" {
			problems = append(problems, fmt.Sprintf("phase %q: %s", phase.Name, problem))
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
