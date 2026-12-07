package tui

import (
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
	require.Nil(t, cmd)
	require.True(t, form.done)
	assert.Equal(t, AnswerSaved, form.result.Outcome)
	assert.Equal(t, "One noisy client starves the rest.", form.result.Text)
}

func TestQuestionFormEmptySaveSkips(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{Question: textQuestion()})

	form.Update(ctrl('s'))
	require.True(t, form.done)
	assert.Equal(t, AnswerSkipped, form.result.Outcome)
	assert.Empty(t, form.result.Text)
}

func TestQuestionFormSkips(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{Question: textQuestion()})
	form.area.SetValue("Half a thought")

	form.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.True(t, form.done)
	assert.Equal(t, AnswerSkipped, form.result.Outcome)
	assert.Empty(t, form.result.Text)
}

func TestQuestionFormQuitsMidAnswer(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{Question: textQuestion()})
	form.area.SetValue("Half a thought")

	form.Update(ctrl('c'))
	require.True(t, form.done)
	assert.Equal(t, AnswerQuit, form.result.Outcome)
}

func TestQuestionFormConsults(t *testing.T) {
	t.Parallel()
	form := newQuestionForm(QuestionOptions{Question: textQuestion()})
	form.area.SetValue("Draft direction")

	form.Update(ctrl('o'))
	require.True(t, form.done)
	assert.Equal(t, AnswerConsult, form.result.Outcome)
	assert.Equal(t, "Draft direction", form.result.Text, "the consult keeps the draft")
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

	form.Update(ctrl('s'))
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
	form.Update(enter())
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
	form.Update(enter())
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

	form.Update(enter())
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
