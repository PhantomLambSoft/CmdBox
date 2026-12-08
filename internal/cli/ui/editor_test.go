package ui

import (
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PhantomLambSoft/CmdBox/internal/settings"
)

// These tests never open a real editor or start a Bubble Tea program. The external-editor tests point $VISUAL at
// this test binary (see TestEditorHelperProcess), which edits the file non-interactively and exits. The in-terminal
// editor is tested by driving its model's Update directly.

const helperEnv = "CB_EDITOR_HELPER"

// TestEditorHelperProcess is not a real test. When re-invoked as a fake $VISUAL by the tests below, it acts on the
// file path it was given according to CB_EDITOR_HELPER_MODE, then exits without reading stdin.
func TestEditorHelperProcess(t *testing.T) {
	if os.Getenv(helperEnv) != "1" {
		t.Skip("helper process for external editor tests")
	}
	path := os.Args[len(os.Args)-1]
	switch os.Getenv("CB_EDITOR_HELPER_MODE") {
	case "write":
		if err := os.WriteFile(path, []byte(os.Getenv("CB_EDITOR_HELPER_CONTENT")), 0o600); err != nil {
			os.Exit(2)
		}
	case "record":
		// Copy what the editor was opened with to a file the test can inspect, and leave the file untouched.
		data, err := os.ReadFile(path)
		if err != nil {
			os.Exit(2)
		}
		if err := os.WriteFile(os.Getenv("CB_EDITOR_HELPER_OUT"), []byte(path+"\n"+string(data)), 0o600); err != nil {
			os.Exit(2)
		}
	case "fail":
		os.Exit(3)
	case "delete":
		_ = os.Remove(path)
	}
	os.Exit(0)
}

// isolateTempDir points the OS temp directory at a per-test directory so the editor's scratch file never lands in
// the user's real temp dir, and returns it so tests can check it is left clean.
func isolateTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	require.Equal(t, dir, os.TempDir(), "temp dir override did not take effect")
	return dir
}

// useHelperEditor sets $VISUAL to this test binary in helper mode.
func useHelperEditor(t *testing.T, mode string) {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	if strings.ContainsAny(exe, " \t") {
		t.Skip("test binary path contains whitespace; $VISUAL is split on whitespace")
	}
	t.Setenv("VISUAL", exe+" -test.run=^TestEditorHelperProcess$")
	t.Setenv("EDITOR", "")
	t.Setenv(helperEnv, "1")
	t.Setenv("CB_EDITOR_HELPER_MODE", mode)
}

func assertDirEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries, "editor temp file should be removed")
}

// --- resolveEditor ---

func TestResolveEditor_PrefersVisual(t *testing.T) {
	t.Setenv("VISUAL", "code --wait")
	t.Setenv("EDITOR", "vim")
	assert.Equal(t, []string{"code", "--wait"}, resolveEditor())
}

func TestResolveEditor_FallsBackToEditor(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "nano -w")
	assert.Equal(t, []string{"nano", "-w"}, resolveEditor())
}

func TestResolveEditor_OSDefault(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	got := resolveEditor()
	require.Len(t, got, 1)
	if runtime.GOOS == "windows" {
		assert.Equal(t, "notepad", got[0])
	} else {
		assert.Contains(t, []string{"nano", "vim", "vi"}, got[0])
	}
}

// --- EditTextExternal ---

func TestEditTextExternal_ReturnsEditedContentAndCleansUp(t *testing.T) {
	tmp := isolateTempDir(t)
	useHelperEditor(t, "write")
	t.Setenv("CB_EDITOR_HELPER_CONTENT", "name = 'edited'\n")

	got, err := EditTextExternal("name = 'original'\n", ".toml")
	require.NoError(t, err)
	assert.Equal(t, "name = 'edited'\n", got)
	assertDirEmpty(t, tmp)
}

func TestEditTextExternal_OpensFileWithInitialContentAndSuffix(t *testing.T) {
	tmp := isolateTempDir(t)
	out := t.TempDir() + string(os.PathSeparator) + "seen.txt"
	useHelperEditor(t, "record")
	t.Setenv("CB_EDITOR_HELPER_OUT", out)

	got, err := EditTextExternal("hello\nworld\n", ".toml")
	require.NoError(t, err)
	assert.Equal(t, "hello\nworld\n", got, "unedited file should round-trip")

	seen, err := os.ReadFile(out)
	require.NoError(t, err)
	path, content, _ := strings.Cut(string(seen), "\n")
	assert.True(t, strings.HasSuffix(path, ".toml"), "temp file should keep the suffix for syntax highlighting: %s", path)
	assert.Contains(t, path, "cb_edit_")
	assert.Equal(t, "hello\nworld\n", content)
	assertDirEmpty(t, tmp)
}

func TestEditTextExternal_EditorFailure(t *testing.T) {
	tmp := isolateTempDir(t)
	useHelperEditor(t, "fail")

	_, err := EditTextExternal("x", ".toml")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "running editor")
	assertDirEmpty(t, tmp)
}

func TestEditTextExternal_EditorNotFound(t *testing.T) {
	tmp := isolateTempDir(t)
	t.Setenv("VISUAL", "cmdbox-no-such-editor-for-tests")

	_, err := EditTextExternal("x", ".toml")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cmdbox-no-such-editor-for-tests")
	assertDirEmpty(t, tmp)
}

func TestEditTextExternal_FileDeletedByEditor(t *testing.T) {
	isolateTempDir(t)
	useHelperEditor(t, "delete")

	_, err := EditTextExternal("x", ".toml")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading edited file")
}

// --- SelectEditor ---

func TestSelectEditor_ExternalUsesConfiguredEditor(t *testing.T) {
	tmp := isolateTempDir(t)
	useHelperEditor(t, "write")
	t.Setenv("CB_EDITOR_HELPER_CONTENT", "from external")

	edit := SelectEditor(true, "ignored", NewPalette(settings.UIColors{}))
	got, err := edit("start")
	require.NoError(t, err)
	assert.Equal(t, "from external", got)
	assertDirEmpty(t, tmp)
}

func TestSelectEditor_InTerminalReturnsEditor(t *testing.T) {
	// Invoking the in-terminal editor would start a full-screen program, so only check one is returned.
	assert.NotNil(t, SelectEditor(false, "title", NewPalette(settings.UIColors{})))
}

// --- in-terminal editor model ---

func ctrlS() tea.KeyPressMsg { return tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl} }
func esc() tea.KeyPressMsg   { return tea.KeyPressMsg{Code: tea.KeyEscape} }

// isQuit reports whether cmd is tea.Quit. It compares function identity rather than running cmd, because other
// commands (such as the cursor blink) sleep before returning.
func isQuit(cmd tea.Cmd) bool {
	return cmd != nil && reflect.ValueOf(cmd).Pointer() == reflect.ValueOf(tea.Quit).Pointer()
}

func update(t *testing.T, e editor, msg tea.Msg) (editor, tea.Cmd) {
	t.Helper()
	m, cmd := e.Update(msg)
	next, ok := m.(editor)
	require.True(t, ok, "Update should return an editor model")
	return next, cmd
}

func TestEditorModel_StartsWithInitialText(t *testing.T) {
	e := newEditor("a = 1\nb = 2", "Edit", NewPalette(settings.UIColors{}))
	assert.Equal(t, "a = 1\nb = 2", e.ta.Value())
	assert.True(t, e.ta.Focused())
	assert.False(t, e.canceled)
	assert.Nil(t, e.Init())
}

func TestEditorModel_CtrlSSavesAndQuits(t *testing.T) {
	e := newEditor("a = 1", "Edit", NewPalette(settings.UIColors{}))
	e, cmd := update(t, e, ctrlS())
	assert.True(t, isQuit(cmd))
	assert.False(t, e.canceled)
	assert.Equal(t, "a = 1", e.ta.Value())
}

func TestEditorModel_EscCancelsAndQuits(t *testing.T) {
	e := newEditor("a = 1", "Edit", NewPalette(settings.UIColors{}))
	e, cmd := update(t, e, esc())
	assert.True(t, isQuit(cmd))
	assert.True(t, e.canceled)
}

func TestEditorModel_TypingEditsText(t *testing.T) {
	e := newEditor("", "Edit", NewPalette(settings.UIColors{}))
	for _, r := range "hi" {
		var cmd tea.Cmd
		e, cmd = update(t, e, tea.KeyPressMsg{Code: r, Text: string(r)})
		assert.False(t, isQuit(cmd))
	}
	assert.Equal(t, "hi", e.ta.Value())
}

func TestEditorModel_FirstResizeMovesCursorToTop(t *testing.T) {
	e := newEditor("one\ntwo\nthree", "Edit", NewPalette(settings.UIColors{}))
	require.Equal(t, 2, e.ta.Line(), "SetValue leaves the cursor at the end")

	e, _ = update(t, e, tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.True(t, e.sized)
	assert.Equal(t, 0, e.ta.Line())
}

func TestEditorModel_LaterResizeKeepsCursor(t *testing.T) {
	e := newEditor("one\ntwo\nthree", "Edit", NewPalette(settings.UIColors{}))
	e, _ = update(t, e, tea.WindowSizeMsg{Width: 80, Height: 24})
	e, _ = update(t, e, tea.KeyPressMsg{Code: tea.KeyDown})
	require.Equal(t, 1, e.ta.Line())

	e, _ = update(t, e, tea.WindowSizeMsg{Width: 100, Height: 30})
	assert.Equal(t, 1, e.ta.Line(), "only the first resize should reset the cursor")
}

func TestEditorModel_ViewShowsTitleAndUsesAltScreen(t *testing.T) {
	e := newEditor("a = 1", "Edit Tag: infra", NewPalette(settings.UIColors{}))
	e, _ = update(t, e, tea.WindowSizeMsg{Width: 80, Height: 24})

	v := e.View()
	assert.True(t, v.AltScreen)
	plain := ansi.Strip(v.Content)
	assert.Contains(t, plain, "Edit Tag: infra")
	assert.Contains(t, plain, "Ctrl+S save")
	assert.Contains(t, plain, "a = 1")
}
