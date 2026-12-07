package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/kalverra/good-vibes/internal/interview"
)

// AnswerOutcome is what a person did with one guided question.
type AnswerOutcome int

const (
	// AnswerSaved means the person answered and the caller should write it.
	AnswerSaved AnswerOutcome = iota
	// AnswerSkipped means the person left the question unanswered.
	AnswerSkipped
	// AnswerConsult means the person asked to consult a model before answering.
	AnswerConsult
	// AnswerQuit means the person left the guided flow.
	AnswerQuit
)

// Choice is one option in a front matter picker.
type Choice struct {
	// Value is the text the answer writes, such as an area name or a slug.
	Value string
	// Summary is the quiet second column, such as an area's one-sentence
	// summary.
	Summary string
}

// QuestionOptions configures one guided question. The form renders the
// question and returns the person's answer; it never writes a document.
type QuestionOptions struct {
	// Title names the flow, such as "Propose rate-limit-api".
	Title string
	// Question is the question to ask.
	Question interview.Question
	// Index and Total place the question in the flow, one-based.
	Index int
	Total int
	// Text is the answer already in the document, if any.
	Text string
	// Notes is the project-relative consult notes path written before the form
	// reopened, so the person sees where the advice landed.
	Notes string
	// Choices fills a front matter picker. A text question leaves it nil.
	Choices []Choice
	// Selected marks choices already set, so a resumed picker can show them.
	Selected []string
	// Multi lets a picker set more than one value. The answer joins them with
	// ", ".
	Multi bool
	// Stdin and Stdout carry the form.
	Stdin  io.Reader
	Stdout io.Writer
	// Editor overrides the $VISUAL/$EDITOR handoff. Nil opens the real editor.
	Editor func(initial string) tea.Cmd
}

// Answer is what a person did with one question.
type Answer struct {
	Outcome AnswerOutcome
	Text    string
}

// editorFinishedMsg reports that the editor handoff ended. A real editor leaves
// its draft at path; an injected editor may supply text directly.
type editorFinishedMsg struct {
	path string
	text string
	err  error
}

// questionForm is the Bubble Tea model for one question.
type questionForm struct {
	opts     QuestionOptions
	area     textarea.Model
	focus    tea.Cmd
	cursor   int
	selected map[string]bool
	width    int
	height   int
	done     bool
	result   Answer
	errMsg   string
}

// newQuestionForm builds the form for one question.
func newQuestionForm(opts QuestionOptions) *questionForm {
	form := &questionForm{opts: opts, selected: make(map[string]bool, len(opts.Selected))}
	for _, value := range opts.Selected {
		form.selected[value] = true
	}
	if opts.Question.Pick == interview.PickNone {
		input := textarea.New()
		input.Prompt = "│ "
		input.ShowLineNumbers = false
		input.Placeholder = "Type your answer. ctrl+s saves it; esc skips the question."
		input.SetValue(opts.Text)
		input.SetHeight(6)
		styles := textarea.DefaultDarkStyles()
		styles.Focused.Base = lipgloss.NewStyle().Foreground(colorText)
		styles.Focused.Text = lipgloss.NewStyle().Foreground(colorText)
		styles.Focused.CursorLine = lipgloss.NewStyle()
		styles.Focused.Prompt = subtleStyle
		styles.Focused.Placeholder = subtleStyle
		styles.Focused.EndOfBuffer = lipgloss.NewStyle()
		styles.Blurred = styles.Focused
		input.SetStyles(styles)
		input.SetWidth(40)
		form.focus = input.Focus()
		form.area = input
	}
	return form
}

// Init starts the text area's cursor blink.
func (m *questionForm) Init() tea.Cmd { return m.focus }

// Update handles one message and returns a command for the text area or the
// editor handoff. A key that finishes the question returns tea.Quit, so the
// real program closes and Ask can read the answer.
func (m *questionForm) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = size.Width
		m.height = size.Height
		m.resize(m.width)
		return m, nil
	}
	if finished, ok := msg.(editorFinishedMsg); ok {
		m.applyEditor(finished)
		return m, nil
	}
	if m.done {
		return m, nil
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	var cmd tea.Cmd
	if m.opts.Question.Pick != interview.PickNone {
		m.handlePickKey(key)
	} else if handled, textCmd := m.handleTextKey(key); handled {
		cmd = textCmd
	} else {
		area, areaCmd := m.area.Update(msg)
		m.area = area
		cmd = areaCmd
	}
	if m.done {
		return m, tea.Quit
	}
	return m, cmd
}

// View renders the current question.
func (m *questionForm) View() tea.View {
	width := m.width
	if width < 40 {
		width = 80
	}
	view := tea.NewView(m.render(width))
	view.AltScreen = true
	return view
}

// handleTextKey handles the form's own keys and leaves the rest for the text
// area.
func (m *questionForm) handleTextKey(key tea.KeyPressMsg) (bool, tea.Cmd) {
	switch key.String() {
	case "ctrl+s":
		m.finish(AnswerSaved, strings.TrimSpace(m.area.Value()))
		return true, nil
	case "esc":
		m.finish(AnswerSkipped, "")
		return true, nil
	case "ctrl+o":
		m.finish(AnswerConsult, strings.TrimSpace(m.area.Value()))
		return true, nil
	case "ctrl+e":
		m.errMsg = ""
		return true, m.openEditor()
	case "ctrl+c":
		m.finish(AnswerQuit, "")
		return true, nil
	}
	return false, nil
}

// handlePickKey moves and confirms a front matter picker.
func (m *questionForm) handlePickKey(key tea.KeyPressMsg) {
	if len(m.opts.Choices) == 0 {
		return
	}
	switch key.String() {
	case "up", "k", "shift+tab":
		m.cursor = (m.cursor - 1 + len(m.opts.Choices)) % len(m.opts.Choices)
	case "down", "j", "tab":
		m.cursor = (m.cursor + 1) % len(m.opts.Choices)
	case " ", "space":
		if m.opts.Multi {
			m.toggle(m.opts.Choices[m.cursor].Value)
			return
		}
		m.finish(AnswerSaved, m.opts.Choices[m.cursor].Value)
	case "enter", "ctrl+s":
		m.confirmPick()
	case "esc":
		m.finish(AnswerSkipped, "")
	case "ctrl+c":
		m.finish(AnswerQuit, "")
	}
}

// toggle flips one multi-select choice.
func (m *questionForm) toggle(value string) {
	m.selected[value] = !m.selected[value]
}

// confirmPick saves the chosen values, or skips when a multi-select has none.
func (m *questionForm) confirmPick() {
	text := m.pickText()
	if text == "" {
		m.finish(AnswerSkipped, "")
		return
	}
	m.finish(AnswerSaved, text)
}

// pickText joins the selected choices in list order.
func (m *questionForm) pickText() string {
	if !m.opts.Multi {
		return m.opts.Choices[m.cursor].Value
	}
	var values []string
	for _, choice := range m.opts.Choices {
		if m.selected[choice.Value] {
			values = append(values, choice.Value)
		}
	}
	return strings.Join(values, ", ")
}

// finish records an outcome and closes the form. An empty answer counts as a
// skip, so saving an untouched field never leaves a question half answered.
func (m *questionForm) finish(outcome AnswerOutcome, text string) {
	if outcome == AnswerSaved && strings.TrimSpace(text) == "" {
		outcome = AnswerSkipped
	}
	m.result = Answer{Outcome: outcome, Text: text}
	m.done = true
}

// openEditor starts the editor handoff on the current answer.
func (m *questionForm) openEditor() tea.Cmd {
	if m.opts.Editor != nil {
		return m.opts.Editor(m.area.Value())
	}
	return editAnswer(m.area.Value())
}

// applyEditor puts an edited answer back into the text area.
func (m *questionForm) applyEditor(finished editorFinishedMsg) {
	if finished.err != nil {
		m.errMsg = finished.err.Error()
		return
	}
	text := finished.text
	if finished.path != "" {
		content, err := os.ReadFile(finished.path)
		_ = os.RemoveAll(filepath.Dir(finished.path))
		if err != nil {
			m.errMsg = err.Error()
			return
		}
		text = string(content)
	}
	m.area.SetValue(strings.TrimRight(text, "\n"))
	m.errMsg = ""
}

// editAnswer writes the current answer to a temp file and opens $VISUAL or
// $EDITOR on it.
func editAnswer(initial string) tea.Cmd {
	dir, err := os.MkdirTemp("", "good-vibes-answer-")
	if err != nil {
		return func() tea.Msg { return editorFinishedMsg{err: err} }
	}
	path := filepath.Join(dir, "answer.md")
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return func() tea.Msg { return editorFinishedMsg{err: err} }
	}
	editor := editorCommand()
	if len(editor) == 0 {
		_ = os.RemoveAll(dir)
		return func() tea.Msg {
			return editorFinishedMsg{err: errors.New("set $VISUAL or $EDITOR to use ctrl+e")}
		}
	}
	args := append(append([]string(nil), editor[1:]...), path)
	//nolint:gosec // the editor is the person's own $VISUAL or $EDITOR choice.
	cmd := exec.CommandContext(context.Background(), editor[0], args...)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return editorFinishedMsg{path: path, err: err}
	})
}

// editorCommand returns the editor argv from $VISUAL or $EDITOR.
func editorCommand() []string {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return strings.Fields(value)
		}
	}
	return nil
}

// resize lays the question out for a terminal width.
func (m *questionForm) resize(width int) {
	if width < 40 {
		width = 40
	}
	content := contentWidth(width, contentMaxWidth)
	if m.opts.Question.Pick == interview.PickNone {
		m.area.SetWidth(max(content-2, 20))
		height := 6
		if m.height > 0 {
			height = min(max(m.height-13, 4), 10)
		}
		m.area.SetHeight(height)
	}
}

// render draws the question, its answer control, and the key footer.
func (m *questionForm) render(width int) string {
	content := contentWidth(width, contentMaxWidth)
	m.resize(width)

	var b strings.Builder
	b.WriteString(renderHeaderBar(m.opts.Title, m.position(), content))
	b.WriteString("\n\n")
	b.WriteString(m.renderQuestion(content))
	b.WriteByte('\n')
	if m.opts.Question.Pick == interview.PickNone {
		b.WriteString(m.area.View())
	} else {
		b.WriteString(m.renderChoices(content))
	}
	if m.errMsg != "" {
		b.WriteString("\n")
		b.WriteString(failStyle.Render("  " + m.errMsg))
	}
	b.WriteString("\n\n")
	b.WriteString(m.footer(content))
	b.WriteByte('\n')
	return b.String()
}

// position is the question's place in the flow.
func (m *questionForm) position() string {
	if m.opts.Total <= 0 {
		return ""
	}
	return fmt.Sprintf("question %d of %d", m.opts.Index, m.opts.Total)
}

// renderQuestion draws the section, the plain question, and one example.
func (m *questionForm) renderQuestion(width int) string {
	var b strings.Builder
	heading := m.opts.Question.Section
	if m.opts.Question.Label != "" {
		heading += " · " + m.opts.Question.Label
	}
	if heading != "" {
		b.WriteString(labelStyle.Render(fit(heading, width)))
		b.WriteByte('\n')
	}
	for _, line := range wrapInline(m.opts.Question.Ask, width) {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if m.opts.Question.Example != "" {
		for _, line := range wrapInlineStyled("For example: "+m.opts.Question.Example, width, subtleStyle) {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	if m.opts.Notes != "" {
		for _, line := range wrapInlineStyled("Notes at "+m.opts.Notes, width, subtleStyle) {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// renderChoices draws a picker with a cursor and, for a multi-select, a check.
func (m *questionForm) renderChoices(width int) string {
	var b strings.Builder
	for i, choice := range m.opts.Choices {
		marker := "  "
		style := valueStyle
		if i == m.cursor {
			marker = selectedStyle.Render("▸ ")
			style = selectedStyle
		}
		box := ""
		if m.opts.Multi {
			if m.selected[choice.Value] {
				box = "[x] "
			} else {
				box = "[ ] "
			}
		}
		line := marker + box + style.Render(choice.Value)
		if choice.Summary != "" {
			line += "  " + subtleStyle.Render(fit(choice.Summary, max(width-lipgloss.Width(line)-2, 0)))
		}
		b.WriteString(fit(line, width))
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

// footer draws the form's keys.
func (m *questionForm) footer(width int) string {
	pairs := []KeyHelp{
		{Key: "ctrl+s", Action: "save"},
		{Key: "esc", Action: "skip"},
		{Key: "ctrl+o", Action: "consult"},
		{Key: "ctrl+e", Action: "editor"},
		{Key: "ctrl+c", Action: "quit"},
	}
	if m.opts.Question.Pick != interview.PickNone {
		pairs = []KeyHelp{
			{Key: "↑/↓", Action: "move"},
			{Key: "space", Action: "toggle"},
			{Key: "enter", Action: "confirm"},
			{Key: "esc", Action: "skip"},
			{Key: "ctrl+c", Action: "quit"},
		}
		if !m.opts.Multi {
			pairs[1] = KeyHelp{Key: "space", Action: "choose"}
		}
	}
	return renderFooterHints(pairs, width)
}

// Ask opens the question form and returns the person's answer. It returns
// ErrCanceled when the form cannot open or the person interrupts it.
func Ask(ctx context.Context, opts QuestionOptions) (*Answer, error) {
	form := newQuestionForm(opts)
	program := tea.NewProgram(
		form,
		tea.WithContext(ctx),
		tea.WithInput(opts.Stdin),
		tea.WithOutput(opts.Stdout),
	)
	final, err := program.Run()
	if err != nil {
		if errors.Is(err, tea.ErrInterrupted) || errors.Is(err, context.Canceled) {
			return nil, ErrCanceled
		}
		return nil, err
	}
	result, ok := final.(*questionForm)
	if !ok || !result.done {
		return nil, ErrCanceled
	}
	return &result.result, nil
}
