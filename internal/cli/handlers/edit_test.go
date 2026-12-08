package handlers

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PhantomLambSoft/CmdBox/internal/cli/ui"
)

// TestMain installs package-wide safety defaults before any test runs: isTerminal reports false and selectEditor
// returns an editor that fails immediately. Together these guarantee that no test in this package can open the
// user's real text editor or a full-screen TUI and hang waiting for input, even if it forgets to stub them. Tests
// that exercise the interactive paths opt in explicitly with withTerminal and withScriptedEditor.
func TestMain(m *testing.M) {
	isTerminal = func() bool { return false }
	selectEditor = func(bool, string, ui.Palette) ui.EditFunc {
		return func(string) (string, error) {
			return "", errors.New("test opened an editor without stubbing selectEditor")
		}
	}
	os.Exit(m.Run())
}

// withTerminal overrides isTerminal for the duration of the test.
func withTerminal(t *testing.T, v bool) {
	t.Helper()
	orig := isTerminal
	isTerminal = func() bool { return v }
	t.Cleanup(func() { isTerminal = orig })
}

// editStep is one scripted editor session: it receives the text the editor would open with and returns what the
// "user" saved.
type editStep func(current string) (string, error)

// scriptedEditor replaces selectEditor with a fake that plays back a fixed list of edit steps and records how it
// was selected and what text each session was opened with.
type scriptedEditor struct {
	t        *testing.T
	steps    []editStep
	inputs   []string
	selected int
	external bool
	title    string
}

func withScriptedEditor(t *testing.T, steps ...editStep) *scriptedEditor {
	t.Helper()
	se := &scriptedEditor{t: t, steps: steps}
	orig := selectEditor
	selectEditor = func(external bool, title string, _ ui.Palette) ui.EditFunc {
		se.selected++
		se.external = external
		se.title = title
		return se.edit
	}
	t.Cleanup(func() { selectEditor = orig })
	return se
}

func (s *scriptedEditor) edit(current string) (string, error) {
	s.inputs = append(s.inputs, current)
	i := len(s.inputs) - 1
	if i >= len(s.steps) {
		// Never block: fail the test and cancel the edit loop.
		s.t.Errorf("editor opened %d times but only %d edits were scripted; last input:\n%s", i+1, len(s.steps), current)
		return "", ui.ErrEditCanceled
	}
	return s.steps[i](current)
}

// keepText saves the buffer untouched.
func keepText(current string) (string, error) { return current, nil }

// saveText replaces the whole buffer with text.
func saveText(text string) editStep {
	return func(string) (string, error) { return text, nil }
}

// addComment appends a comment line, which changes the text but not any values.
func addComment(current string) (string, error) { return current + "\n# just a note\n", nil }

// failEdit makes the editor itself return err (e.g. the editor process crashed, or the user pressed Esc).
func failEdit(err error) editStep {
	return func(string) (string, error) { return "", err }
}

// --- editAsTOML ---

type sampleEditable struct {
	Name  string `toml:"name"`
	Count int    `toml:"count"`
}

func TestEditAsTOML_OpensWithHeaderAndEncodedValues(t *testing.T) {
	se := withScriptedEditor(t, keepText)
	_, _, err := editAsTOML(sampleEditable{Name: "a", Count: 2}, se.edit, nil)
	require.NoError(t, err)

	require.Len(t, se.inputs, 1)
	assert.True(t, strings.HasPrefix(se.inputs[0], editHeader), "buffer should start with the instruction header")
	assert.Contains(t, se.inputs[0], "name = ")
	assert.Contains(t, se.inputs[0], "count = 2")
}

func TestEditAsTOML_UnchangedReturnsCurrentNotChanged(t *testing.T) {
	current := sampleEditable{Name: "a", Count: 2}
	se := withScriptedEditor(t, keepText)

	got, changed, err := editAsTOML(current, se.edit, nil)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, current, got)
}

func TestEditAsTOML_LineEndingAndWhitespaceOnlyChangesAreUnchanged(t *testing.T) {
	se := withScriptedEditor(t, func(current string) (string, error) {
		return "\n" + strings.ReplaceAll(current, "\n", "\r\n") + "\r\n\r\n", nil
	})

	_, changed, err := editAsTOML(sampleEditable{Name: "a"}, se.edit, nil)
	require.NoError(t, err)
	assert.False(t, changed)
}

func TestEditAsTOML_EmptyBufferCancels(t *testing.T) {
	for name, text := range map[string]string{
		"empty":            "",
		"whitespace":       "  \n\t\n",
		"only error lines": editErrorPrefix + "something broke\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			se := withScriptedEditor(t, saveText(text))
			_, changed, err := editAsTOML(sampleEditable{Name: "a"}, se.edit, nil)
			assert.ErrorIs(t, err, ui.ErrEditCanceled)
			assert.False(t, changed)
		})
	}
}

func TestEditAsTOML_EditorErrorIsReturned(t *testing.T) {
	boom := errors.New("editor crashed")
	se := withScriptedEditor(t, failEdit(boom))

	_, changed, err := editAsTOML(sampleEditable{Name: "a"}, se.edit, nil)
	assert.ErrorIs(t, err, boom)
	assert.False(t, changed)
}

func TestEditAsTOML_ValidChangeReturnsCandidate(t *testing.T) {
	se := withScriptedEditor(t, saveText("name = 'b'\ncount = 7\n"))

	got, changed, err := editAsTOML(sampleEditable{Name: "a", Count: 2}, se.edit, nil)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, sampleEditable{Name: "b", Count: 7}, got)
}

func TestEditAsTOML_ValidateAcceptsCandidate(t *testing.T) {
	var validated []sampleEditable
	se := withScriptedEditor(t, saveText("name = 'b'\n"))

	got, changed, err := editAsTOML(sampleEditable{Name: "a"}, se.edit, func(s sampleEditable) error {
		validated = append(validated, s)
		return nil
	})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "b", got.Name)
	assert.Equal(t, []sampleEditable{{Name: "b"}}, validated)
}

func TestEditAsTOML_InvalidTOMLReopensWithErrorThenAccepts(t *testing.T) {
	se := withScriptedEditor(t,
		saveText("name = 'b\n"), // unterminated string
		saveText("name = 'b'\n"),
	)

	got, changed, err := editAsTOML(sampleEditable{Name: "a"}, se.edit, nil)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "b", got.Name)

	require.Len(t, se.inputs, 2)
	assert.True(t, strings.HasPrefix(se.inputs[1], editErrorPrefix), "second session should lead with the error")
	assert.Contains(t, se.inputs[1], "name = 'b\n", "user's broken text should be preserved for fixing")
}

func TestEditAsTOML_UnknownFieldIsRejected(t *testing.T) {
	se := withScriptedEditor(t,
		saveText("name = 'b'\nbogus = 1\n"),
		saveText("name = 'b'\n"),
	)

	_, changed, err := editAsTOML(sampleEditable{Name: "a"}, se.edit, nil)
	require.NoError(t, err)
	assert.True(t, changed)
	require.Len(t, se.inputs, 2)
	assert.True(t, strings.HasPrefix(se.inputs[1], editErrorPrefix))
}

func TestEditAsTOML_WrongTypeIsRejected(t *testing.T) {
	se := withScriptedEditor(t,
		saveText("count = 'lots'\n"),
		saveText("count = 3\n"),
	)

	got, _, err := editAsTOML(sampleEditable{}, se.edit, nil)
	require.NoError(t, err)
	assert.Equal(t, 3, got.Count)
	require.Len(t, se.inputs, 2)
	assert.True(t, strings.HasPrefix(se.inputs[1], editErrorPrefix))
}

func TestEditAsTOML_ValidationErrorReopensWithMessage(t *testing.T) {
	se := withScriptedEditor(t,
		saveText("name = ''\n"),
		saveText("name = 'ok'\n"),
	)
	validate := func(s sampleEditable) error {
		if s.Name == "" {
			return errors.New("name cannot be blank")
		}
		return nil
	}

	got, changed, err := editAsTOML(sampleEditable{Name: "a"}, se.edit, validate)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "ok", got.Name)

	require.Len(t, se.inputs, 2)
	assert.Equal(t, editErrorPrefix+"name cannot be blank\n\nname = ''\n", se.inputs[1])
}

func TestEditAsTOML_ErrorsDoNotAccumulateAcrossRetries(t *testing.T) {
	se := withScriptedEditor(t,
		saveText("name = ''\n"),
		keepText, // save again without fixing anything
		saveText("name = 'ok'\n"),
	)
	validate := func(s sampleEditable) error {
		if s.Name == "" {
			return errors.New("name cannot be blank")
		}
		return nil
	}

	_, _, err := editAsTOML(sampleEditable{Name: "a"}, se.edit, validate)
	require.NoError(t, err)

	require.Len(t, se.inputs, 3)
	assert.Equal(t, 1, strings.Count(se.inputs[2], editErrorPrefix), "old error lines should be replaced, not stacked")
}

func TestEditAsTOML_CancelAfterValidationError(t *testing.T) {
	se := withScriptedEditor(t,
		saveText("name = ''\n"),
		saveText(""),
	)
	validate := func(s sampleEditable) error {
		if s.Name == "" {
			return errors.New("name cannot be blank")
		}
		return nil
	}

	_, _, err := editAsTOML(sampleEditable{Name: "a"}, se.edit, validate)
	assert.ErrorIs(t, err, ui.ErrEditCanceled)
}

func TestEditAsTOML_EncodeErrorDoesNotOpenEditor(t *testing.T) {
	se := withScriptedEditor(t)

	_, _, err := editAsTOML(map[string]any{"ch": make(chan int)}, se.edit, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "encoding for edit")
	assert.Empty(t, se.inputs)
}

// --- edit helpers ---

func TestWithEditError_PrefixesEveryLine(t *testing.T) {
	got := withEditError("name = 1\n", errors.New("line one\nline two"))
	assert.Equal(t, "# ERROR: line one\n# ERROR: line two\n\nname = 1\n", got)
}

func TestStripEditErrors(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"no errors":        {"name = 1\n", "name = 1\n"},
		"leading errors":   {"# ERROR: bad\n\nname = 1\n", "name = 1\n"},
		"crlf":             {"# ERROR: bad\r\n\r\nname = 1\r\n", "name = 1\n"},
		"other comments":   {"# keep me\nname = 1\n", "# keep me\nname = 1\n"},
		"interleaved":      {"a = 1\n# ERROR: x\nb = 2\n", "a = 1\nb = 2\n"},
		"round trip":       {withEditError("a = 1\n", errors.New("x\ny")), "a = 1\n"},
		"only error lines": {"# ERROR: a\n# ERROR: b\n", ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, stripEditErrors(c.in))
		})
	}
}

func TestNormalizeEdit(t *testing.T) {
	assert.Equal(t, "a = 1\nb = 2", normalizeEdit("\r\n a = 1\r\nb = 2\r\n\r\n"))
	assert.Equal(t, normalizeEdit("a\n"), normalizeEdit("a\r\n"))
}

func TestSetOrClear(t *testing.T) {
	cases := []struct {
		name, original, edited string
		wantValue              *string
		wantClear              bool
	}{
		{name: "unchanged", original: "/srv", edited: "/srv"},
		{name: "unchanged with padding", original: "/srv", edited: "  /srv  "},
		{name: "both blank", original: "", edited: "   "},
		{name: "cleared", original: "/srv", edited: "", wantClear: true},
		{name: "cleared with whitespace", original: "/srv", edited: "  ", wantClear: true},
		{name: "set from blank", original: "", edited: "/new", wantValue: ptr("/new")},
		{name: "changed is trimmed", original: "/srv", edited: " /new ", wantValue: ptr("/new")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var value *string
			var clear bool
			setOrClear(c.original, c.edited, &value, &clear)
			assert.Equal(t, c.wantValue, value)
			assert.Equal(t, c.wantClear, clear)
		})
	}
}

func TestDeref(t *testing.T) {
	assert.Equal(t, "", deref[string](nil))
	assert.Equal(t, 0, deref[int](nil))
	assert.Equal(t, "x", deref(ptr("x")))
	assert.Equal(t, 5, deref(ptr(5)))
}

func ptr[T any](v T) *T { return &v }
