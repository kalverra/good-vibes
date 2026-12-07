package tui

import (
	"bytes"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/interview"
)

// ctrl builds one control-key event.
func ctrl(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Mod: tea.ModCtrl}
}

// requireQuit fails unless cmd stops the real program.
func requireQuit(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	require.NotNil(t, cmd, "a finished question must return a command")
	_, ok := cmd().(tea.QuitMsg)
	require.True(t, ok, "a finished question must return tea.Quit")
}

// textQuestion is a proposal question with a whole-section answer.
func textQuestion() interview.Question {
	return interview.Question{
		ID:      "context",
		Section: docshape.Context,
		Ask:     "What happens today?",
		Example: "Every client shares one limit.",
	}
}

func TestQuestionFormSavesText(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{
		Title:    "Propose demo",
		Question: textQuestion(),
		Index:    1,
		Total:    3,
	})
	form.area.SetValue("One noisy client starves the rest.")

	_, cmd := form.Update(ctrl('s'))
	requireQuit(t, cmd)
	require.True(t, form.done)
	assert.Equal(t, AnswerSaved, form.result.Outcome)
	assert.Equal(t, "One noisy client starves the rest.", form.result.Text)
}

func TestQuestionFormEmptySaveSkips(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{Question: textQuestion()})

	_, cmd := form.Update(ctrl('s'))
	requireQuit(t, cmd)
	require.True(t, form.done)
	assert.Equal(t, AnswerSkipped, form.result.Outcome)
	assert.Empty(t, form.result.Text)
}

func TestQuestionFormSkips(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{Question: textQuestion()})
	form.area.SetValue("Half a thought")

	_, cmd := form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	requireQuit(t, cmd)
	require.True(t, form.done)
	assert.Equal(t, AnswerSkipped, form.result.Outcome)
	assert.Empty(t, form.result.Text)
}

func TestQuestionFormQuitsMidAnswer(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{Question: textQuestion()})
	form.area.SetValue("Half a thought")

	_, cmd := form.Update(ctrl('c'))
	requireQuit(t, cmd)
	require.True(t, form.done)
	assert.Equal(t, AnswerQuit, form.result.Outcome)
}

func TestQuestionFormConsults(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{Question: textQuestion()})
	form.area.SetValue("Draft direction")

	_, cmd := form.Update(ctrl('o'))
	requireQuit(t, cmd)
	require.True(t, form.done)
	assert.Equal(t, AnswerConsult, form.result.Outcome)
	assert.Equal(t, "Draft direction", form.result.Text, "the consult keeps the draft")
}

func TestQuestionFormResizesWindow(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{Question: textQuestion()})

	_, cmd := form.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	require.Nil(t, cmd)
	assert.Equal(t, 120, form.width)
	assert.Equal(t, 40, form.height)
}

func TestQuestionFormEditorHandoff(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{
		Question: textQuestion(),
		Editor: func(initial string) tea.Cmd {
			assert.Equal(t, "draft", initial)
			return func() tea.Msg { return editorFinishedMsg{text: "edited in the editor\n"} }
		},
	})
	form.area.SetValue("draft")

	_, cmd := form.Update(ctrl('e'))
	require.NotNil(t, cmd)
	form.Update(cmd())
	assert.Equal(t, "edited in the editor", form.area.Value())

	_, quit := form.Update(ctrl('s'))
	requireQuit(t, quit)
	require.True(t, form.done)
	assert.Equal(t, "edited in the editor", form.result.Text)
}

func TestQuestionFormAreaPicker(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{
		Question: interview.Question{ID: "area", Pick: interview.PickArea},
		Choices: []Choice{
			{Value: "changes", Summary: "Change files."},
			{Value: "docs", Summary: "The docs tree."},
		},
	})

	form.Update(press('j', "j"))
	_, cmd := form.Update(enter())
	requireQuit(t, cmd)
	require.True(t, form.done)
	assert.Equal(t, AnswerSaved, form.result.Outcome)
	assert.Equal(t, "docs", form.result.Text)
}

func TestQuestionFormMultiPicker(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{
		Question: interview.Question{ID: "amends", Pick: interview.PickAmends},
		Multi:    true,
		Choices: []Choice{
			{Value: "architecture"},
			{Value: "glossary"},
			{Value: "readme"},
		},
	})

	form.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	form.Update(press('j', "j"))
	form.Update(press('j', "j"))
	form.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	_, cmd := form.Update(enter())
	requireQuit(t, cmd)
	require.True(t, form.done)
	assert.Equal(t, AnswerSaved, form.result.Outcome)
	assert.Equal(t, "architecture, readme", form.result.Text)
}

func TestQuestionFormMultiPickerNeedsAChoice(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{
		Question: interview.Question{ID: "depends-on", Pick: interview.PickDependsOn},
		Multi:    true,
		Choices:  []Choice{{Value: "other-change"}},
	})

	_, cmd := form.Update(enter())
	requireQuit(t, cmd)
	require.True(t, form.done)
	assert.Equal(t, AnswerSkipped, form.result.Outcome)
}

func TestQuestionFormShowsConsultNotes(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{
		Question: textQuestion(),
		Notes:    "changes/demo/consults/01-what-happens-today.md",
	})

	view := plain(form.render(100))

	assert.Contains(t, view, "Notes at changes/demo/consults/01-what-happens-today.md")
}

func TestAskReturnsWhenKeysFinish(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		opts  QuestionOptions
		want  Answer
	}{
		{
			name:  "save",
			input: "One noisy client.\x13",
			opts:  QuestionOptions{Question: textQuestion()},
			want:  Answer{Outcome: AnswerSaved, Text: "One noisy client."},
		},
		{
			name:  "skip",
			input: "\x1b",
			opts:  QuestionOptions{Question: textQuestion()},
			want:  Answer{Outcome: AnswerSkipped},
		},
		{
			name:  "consult",
			input: "Draft direction\x0f",
			opts:  QuestionOptions{Question: textQuestion()},
			want:  Answer{Outcome: AnswerConsult, Text: "Draft direction"},
		},
		{
			name:  "picker",
			input: "j\r",
			opts: QuestionOptions{
				Question: interview.Question{ID: "area", Pick: interview.PickArea},
				Choices:  []Choice{{Value: "changes"}, {Value: "docs"}},
			},
			want: Answer{Outcome: AnswerSaved, Text: "docs"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			opts := test.opts
			opts.Stdin = strings.NewReader(test.input)
			opts.Stdout = &bytes.Buffer{}
			got, err := Ask(t.Context(), opts)
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, test.want, *got)
		})
	}
}

func TestQuestionFormFooterHints(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{
		Title:    "Propose demo",
		Question: textQuestion(),
		Index:    1,
		Total:    2,
	})
	view := plain(form.render(100))
	assert.Contains(t, view, "Propose demo")
	assert.Contains(t, view, "question 1 of 2")
	assert.Contains(t, view, "Context")
	assert.Contains(t, view, "ctrl+s")
	assert.Contains(t, view, "save")
	assert.Contains(t, view, "ctrl+o")
	assert.Contains(t, view, "consult")
	assert.Contains(t, view, "ctrl+e")
	assert.Contains(t, view, "editor")

	pick := newQuestionForm(QuestionOptions{
		Title:    "Propose demo",
		Question: interview.Question{ID: "area", Pick: interview.PickArea},
		Choices:  []Choice{{Value: "docs"}},
	})
	pickView := plain(pick.render(100))
	assert.Contains(t, pickView, "space")
	assert.Contains(t, pickView, "enter")
	assert.Contains(t, pickView, "confirm")
}
