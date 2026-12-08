package handlers

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PhantomLambSoft/CmdBox/internal/cli/ui"
	"github.com/PhantomLambSoft/CmdBox/internal/models"
	"github.com/PhantomLambSoft/CmdBox/internal/services"
)

// sampleCommand is the stored command most edit tests start from.
func sampleCommand() *models.Command {
	return &models.Command{
		Alias:       "deploy",
		Template:    "make deploy",
		Description: ptr("ships it"),
		Cwd:         ptr("/srv"),
		Env:         ptr(`{"A":"1"}`),
		Timeout:     ptr(30),
	}
}

func sampleEditableCommand() editableCommand {
	return editableCommand{
		Alias:       "deploy",
		Template:    "make deploy",
		Description: "ships it",
		Cwd:         "/srv",
		Env:         map[string]string{"A": "1"},
		Timeout:     30,
	}
}

// commandTOML renders a complete edited buffer; env is an inline TOML table such as "{ A = '1' }".
func commandTOML(alias, template, description, cwd, shell, env string, timeout int) string {
	return fmt.Sprintf("alias = %q\ntemplate = %q\ndescription = %q\ncwd = %q\nshell = %q\nenv = %s\ntimeout = %d\n",
		alias, template, description, cwd, shell, env, timeout)
}

// --- conversions ---

func TestCommandToEditable_AllFields(t *testing.T) {
	cmd := sampleCommand()
	cmd.Shell = ptr("bash")

	got, err := commandToEditable(*cmd)
	require.NoError(t, err)
	want := sampleEditableCommand()
	want.Shell = "bash"
	assert.Equal(t, want, got)
}

func TestCommandToEditable_OptionalFieldsNil(t *testing.T) {
	got, err := commandToEditable(models.Command{Alias: "a", Template: "t"})
	require.NoError(t, err)
	assert.Equal(t, editableCommand{Alias: "a", Template: "t", Env: map[string]string{}}, got)
	assert.NotNil(t, got.Env, "env should be an empty map so it encodes as {} rather than being omitted")
}

func TestCommandToEditable_InvalidStoredEnv(t *testing.T) {
	_, err := commandToEditable(models.Command{Alias: "a", Template: "t", Env: ptr("not json")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "decoding stored environment")
}

func TestDecodeStoredEnv(t *testing.T) {
	env, err := decodeStoredEnv(nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{}, env)

	env, err = decodeStoredEnv(ptr(""))
	require.NoError(t, err)
	assert.Equal(t, map[string]string{}, env)

	env, err = decodeStoredEnv(ptr(`{"A":"1","B":"two"}`))
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"A": "1", "B": "two"}, env)

	_, err = decodeStoredEnv(ptr(`["A"]`))
	assert.Error(t, err)
}

func TestEditableToCommand(t *testing.T) {
	cases := []struct {
		name    string
		modify  func(e *editableCommand)
		want    services.UpdateCommandConfig
		wantErr string
	}{
		{name: "unchanged", modify: func(e *editableCommand) {}},
		{name: "rename", modify: func(e *editableCommand) { e.Alias = "ship" }, want: services.UpdateCommandConfig{NewAlias: ptr("ship")}},
		{name: "rename is trimmed", modify: func(e *editableCommand) { e.Alias = "  ship " }, want: services.UpdateCommandConfig{NewAlias: ptr("ship")}},
		{name: "alias padding only", modify: func(e *editableCommand) { e.Alias = " deploy " }},
		{name: "blank alias", modify: func(e *editableCommand) { e.Alias = "  " }, wantErr: "alias cannot be blank"},
		{name: "template", modify: func(e *editableCommand) { e.Template = "make ship" }, want: services.UpdateCommandConfig{Template: ptr("make ship")}},
		{name: "blank template", modify: func(e *editableCommand) { e.Template = " \n " }, wantErr: "template cannot be blank"},
		{name: "cwd changed", modify: func(e *editableCommand) { e.Cwd = "/opt" }, want: services.UpdateCommandConfig{Cwd: ptr("/opt")}},
		{name: "cwd cleared", modify: func(e *editableCommand) { e.Cwd = "" }, want: services.UpdateCommandConfig{ClearCwd: true}},
		{name: "shell set", modify: func(e *editableCommand) { e.Shell = "zsh" }, want: services.UpdateCommandConfig{Shell: ptr("zsh")}},
		{name: "env changed", modify: func(e *editableCommand) { e.Env = map[string]string{"A": "2", "B": "3"} }, want: services.UpdateCommandConfig{Env: map[string]string{"A": "2", "B": "3"}}},
		{name: "env cleared", modify: func(e *editableCommand) { e.Env = map[string]string{} }, want: services.UpdateCommandConfig{ClearEnv: true}},
		{name: "env removed", modify: func(e *editableCommand) { e.Env = nil }, want: services.UpdateCommandConfig{ClearEnv: true}},
		{name: "timeout changed", modify: func(e *editableCommand) { e.Timeout = 45 }, want: services.UpdateCommandConfig{Timeout: ptr(45)}},
		{name: "timeout cleared", modify: func(e *editableCommand) { e.Timeout = 0 }, want: services.UpdateCommandConfig{ClearTimeout: true}},
		{name: "negative timeout", modify: func(e *editableCommand) { e.Timeout = -1 }, wantErr: "timeout cannot be negative"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			edited := sampleEditableCommand()
			c.modify(&edited)

			got, err := editableToCommand(sampleEditableCommand(), edited)
			if c.wantErr != "" {
				assert.EqualError(t, err, c.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}

func TestEditableToCommand_EmptyEnvVsMissingEnvIsNoChange(t *testing.T) {
	original := editableCommand{Alias: "a", Template: "t", Env: map[string]string{}}
	edited := editableCommand{Alias: "a", Template: "t"}

	got, err := editableToCommand(original, edited)
	require.NoError(t, err)
	assert.Equal(t, services.UpdateCommandConfig{}, got)
}

func TestEditableToCommand_DescriptionEdits(t *testing.T) {
	// The editor offers a description field ("Blank to clear"), so edits to it must reach the service.
	t.Run("changed", func(t *testing.T) {
		edited := sampleEditableCommand()
		edited.Description = "ships it fast"

		got, err := editableToCommand(sampleEditableCommand(), edited)
		require.NoError(t, err)
		assert.Equal(t, ptr("ships it fast"), got.Description)
	})
	t.Run("cleared", func(t *testing.T) {
		edited := sampleEditableCommand()
		edited.Description = ""

		got, err := editableToCommand(sampleEditableCommand(), edited)
		require.NoError(t, err)
		assert.Equal(t, ptr(""), got.Description)
	})
}

// --- editCommandInteractive ---

func TestEditCommandInteractive_LookupErrorDoesNotOpenEditor(t *testing.T) {
	fake := &fakeCommandService{getErr: errors.New("not found")}
	se := withScriptedEditor(t)

	_, changed, err := editCommandInteractive(fake, UpdateCmdArgs{CurrentAlias: "deploy", Profile: "work"}, ui.Palette{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "getting command")
	assert.Contains(t, err.Error(), "not found")
	assert.False(t, changed)
	assert.Equal(t, "deploy", fake.getAlias)
	require.NotNil(t, fake.getProfile)
	assert.Equal(t, "work", *fake.getProfile)
	assert.Zero(t, se.selected)
}

func TestEditCommandInteractive_InvalidStoredEnvDoesNotOpenEditor(t *testing.T) {
	cmd := sampleCommand()
	cmd.Env = ptr("{broken")
	fake := &fakeCommandService{getCmd: cmd}
	se := withScriptedEditor(t)

	_, changed, err := editCommandInteractive(fake, UpdateCmdArgs{CurrentAlias: "deploy"}, ui.Palette{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "decoding stored environment")
	assert.False(t, changed)
	assert.Zero(t, se.selected)
}

func TestEditCommandInteractive_SelectsEditorWithTitleAndMode(t *testing.T) {
	for _, external := range []bool{false, true} {
		fake := &fakeCommandService{getCmd: sampleCommand()}
		se := withScriptedEditor(t, keepText)

		_, _, err := editCommandInteractive(fake, UpdateCmdArgs{CurrentAlias: "deploy", External: external}, ui.Palette{})
		require.NoError(t, err)
		assert.Equal(t, 1, se.selected)
		assert.Equal(t, external, se.external)
		assert.Equal(t, "Edit Command: deploy", se.title)
	}
}

func TestEditCommandInteractive_OpensWithCurrentValues(t *testing.T) {
	fake := &fakeCommandService{getCmd: sampleCommand()}
	se := withScriptedEditor(t, keepText)

	_, _, err := editCommandInteractive(fake, UpdateCmdArgs{CurrentAlias: "deploy"}, ui.Palette{})
	require.NoError(t, err)
	require.Len(t, se.inputs, 1)
	for _, want := range []string{"deploy", "make deploy", "ships it", "/srv", "A = ", "timeout = 30"} {
		assert.Contains(t, se.inputs[0], want)
	}
}

func TestEditCommandInteractive_Outcomes(t *testing.T) {
	cases := []struct {
		name        string
		step        editStep
		wantChanged bool
		wantCfg     services.UpdateCommandConfig
		wantErr     error
	}{
		{name: "unchanged", step: keepText},
		{name: "comment only", step: addComment},
		{name: "same values reformatted", step: saveText(commandTOML("deploy", "make deploy", "ships it", "/srv", "", "{ A = '1' }", 30))},
		{name: "canceled", step: saveText(""), wantErr: ui.ErrEditCanceled},
		{name: "escape", step: failEdit(ui.ErrEditCanceled), wantErr: ui.ErrEditCanceled},
		{
			name:        "changed",
			step:        saveText(commandTOML("ship", "make ship", "ships it", "", "zsh", "{ B = '2' }", 0)),
			wantChanged: true,
			wantCfg: services.UpdateCommandConfig{
				NewAlias:     ptr("ship"),
				Template:     ptr("make ship"),
				ClearCwd:     true,
				Shell:        ptr("zsh"),
				Env:          map[string]string{"B": "2"},
				ClearTimeout: true,
			},
		},
		{
			name:        "env cleared",
			step:        saveText(commandTOML("deploy", "make deploy", "ships it", "/srv", "", "{}", 30)),
			wantChanged: true,
			wantCfg:     services.UpdateCommandConfig{ClearEnv: true},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeCommandService{getCmd: sampleCommand()}
			withScriptedEditor(t, c.step)

			cfg, changed, err := editCommandInteractive(fake, UpdateCmdArgs{CurrentAlias: "deploy"}, ui.Palette{})
			if c.wantErr != nil {
				assert.ErrorIs(t, err, c.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, c.wantChanged, changed)
			assert.Equal(t, c.wantCfg, cfg)
		})
	}
}

func TestEditCommandInteractive_InvalidValuesReopenWithError(t *testing.T) {
	fake := &fakeCommandService{getCmd: sampleCommand()}
	se := withScriptedEditor(t,
		saveText(commandTOML("deploy", "", "ships it", "/srv", "", "{ A = '1' }", 30)),
		saveText(commandTOML("deploy", "make deploy", "ships it", "/srv", "", "{ A = '1' }", -5)),
		saveText(commandTOML("deploy", "make deploy", "ships it", "/srv", "", "{ A = '1' }", 60)),
	)

	cfg, changed, err := editCommandInteractive(fake, UpdateCmdArgs{CurrentAlias: "deploy"}, ui.Palette{})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, services.UpdateCommandConfig{Timeout: ptr(60)}, cfg)

	require.Len(t, se.inputs, 3)
	assert.True(t, strings.HasPrefix(se.inputs[1], editErrorPrefix+"template cannot be blank"))
	assert.True(t, strings.HasPrefix(se.inputs[2], editErrorPrefix+"timeout cannot be negative"))
}

func TestEditCommandInteractive_EnvWrongTypeReopensWithError(t *testing.T) {
	fake := &fakeCommandService{getCmd: sampleCommand()}
	se := withScriptedEditor(t,
		saveText(commandTOML("deploy", "make deploy", "ships it", "/srv", "", "'A=1'", 30)),
		saveText(""),
	)

	_, _, err := editCommandInteractive(fake, UpdateCmdArgs{CurrentAlias: "deploy"}, ui.Palette{})
	assert.ErrorIs(t, err, ui.ErrEditCanceled)
	require.Len(t, se.inputs, 2)
	assert.True(t, strings.HasPrefix(se.inputs[1], editErrorPrefix))
}

// --- RunUpdateCmd interactive paths ---

func TestRunUpdateCmd_NoFlags_Terminal_AppliesEdit(t *testing.T) {
	fake := &fakeCommandService{getCmd: sampleCommand(), updateCmd: &models.Command{Alias: "ship"}}
	withFakeContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, saveText(commandTOML("ship", "make deploy", "ships it", "/srv", "", "{ A = '1' }", 30)))

	out := captureStdout(t, func() {
		require.NoError(t, RunUpdateCmd(UpdateCmdArgs{CurrentAlias: "deploy", Profile: "work"}))
	})

	assert.Equal(t, 1, se.selected)
	assert.False(t, se.external)
	require.NotNil(t, fake.getProfile)
	assert.Equal(t, "work", *fake.getProfile)
	assert.Equal(t, "deploy", fake.updateAlias)
	require.NotNil(t, fake.updateProfile)
	assert.Equal(t, "work", *fake.updateProfile)
	assert.Equal(t, services.UpdateCommandConfig{NewAlias: ptr("ship")}, fake.updateInput)
	assert.Contains(t, out, "ship")
}

func TestRunUpdateCmd_ExternalFlagIsForwarded(t *testing.T) {
	fake := &fakeCommandService{getCmd: sampleCommand()}
	withFakeContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, keepText)

	captureStdout(t, func() {
		require.NoError(t, RunUpdateCmd(UpdateCmdArgs{CurrentAlias: "deploy", External: true}))
	})
	assert.True(t, se.external)
}

func TestRunUpdateCmd_EditModeOverridesFieldFlags(t *testing.T) {
	fake := &fakeCommandService{getCmd: sampleCommand(), updateCmd: &models.Command{Alias: "deploy"}}
	withFakeContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, saveText(commandTOML("deploy", "make edited", "ships it", "/srv", "", "{ A = '1' }", 30)))

	captureStdout(t, func() {
		require.NoError(t, RunUpdateCmd(UpdateCmdArgs{
			CurrentAlias: "deploy", HasTemplate: true, Template: "from flag", EditMode: true,
		}))
	})

	assert.Equal(t, 1, se.selected)
	assert.Equal(t, services.UpdateCommandConfig{Template: ptr("make edited")}, fake.updateInput)
}

func TestRunUpdateCmd_NoFlags_NotTerminal_Errors(t *testing.T) {
	fake := &fakeCommandService{}
	withFakeContainer(t, fake, nil)
	withTerminal(t, false)
	se := withScriptedEditor(t)

	err := RunUpdateCmd(UpdateCmdArgs{CurrentAlias: "deploy"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nothing to update")
	assert.Zero(t, se.selected)
	assert.Empty(t, fake.updateAlias)
}

func TestRunUpdateCmd_EditMode_NotTerminal_Errors(t *testing.T) {
	fake := &fakeCommandService{}
	withFakeContainer(t, fake, nil)
	withTerminal(t, false)
	se := withScriptedEditor(t)

	err := RunUpdateCmd(UpdateCmdArgs{CurrentAlias: "deploy", NewAlias: "x", EditMode: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nothing to update")
	assert.Zero(t, se.selected)
	assert.Empty(t, fake.updateAlias)
}

func TestRunUpdateCmd_FieldFlagsSkipEditorEvenInTerminal(t *testing.T) {
	// Each flag on its own should count as an explicit update and bypass the editor.
	cases := map[string]UpdateCmdArgs{
		"alias":         {NewAlias: "x"},
		"template":      {HasTemplate: true, Template: "x"},
		"description":   {HasDescription: true, Description: "x"},
		"cwd":           {HasCwd: true, Cwd: "/x"},
		"clear-cwd":     {ClearCwd: true},
		"shell":         {HasShell: true, Shell: "sh"},
		"clear-shell":   {ClearShell: true},
		"env":           {HasEnv: true, Env: []string{"A=1"}},
		"clear-env":     {ClearEnv: true},
		"timeout":       {HasTimeout: true, Timeout: 5},
		"clear-timeout": {ClearTimeout: true},
		"set":           {SetPairs: "template=x"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			fake := &fakeCommandService{updateCmd: &models.Command{Alias: "deploy"}}
			withFakeContainer(t, fake, nil)
			withTerminal(t, true)
			se := withScriptedEditor(t)

			args.CurrentAlias = "deploy"
			captureStdout(t, func() {
				require.NoError(t, RunUpdateCmd(args))
			})
			assert.Zero(t, se.selected)
			assert.Equal(t, "deploy", fake.updateAlias)
		})
	}
}

func TestRunUpdateCmd_Interactive_NoUpdateOutcomes(t *testing.T) {
	cases := []struct {
		name    string
		step    editStep
		wantOut string
	}{
		{name: "canceled", step: saveText(""), wantOut: "Edit canceled"},
		{name: "escape", step: failEdit(ui.ErrEditCanceled), wantOut: "Edit canceled"},
		{name: "unchanged", step: keepText, wantOut: "No changes made"},
		{name: "comment only", step: addComment, wantOut: "No changes made"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The fake returns a value from Update so a regression fails here rather than panicking.
			fake := &fakeCommandService{getCmd: sampleCommand(), updateCmd: &models.Command{Alias: "deploy"}}
			withFakeContainer(t, fake, nil)
			withTerminal(t, true)
			withScriptedEditor(t, c.step)

			out := captureStdout(t, func() {
				require.NoError(t, RunUpdateCmd(UpdateCmdArgs{CurrentAlias: "deploy"}))
			})
			assert.Contains(t, out, c.wantOut)
			assert.Empty(t, fake.updateAlias, "service should not be called")
		})
	}
}

func TestRunUpdateCmd_Interactive_EditorErrorIsReturned(t *testing.T) {
	fake := &fakeCommandService{getCmd: sampleCommand()}
	withFakeContainer(t, fake, nil)
	withTerminal(t, true)
	boom := errors.New("editor crashed")
	withScriptedEditor(t, failEdit(boom))

	err := RunUpdateCmd(UpdateCmdArgs{CurrentAlias: "deploy"})
	assert.ErrorIs(t, err, boom)
	assert.Empty(t, fake.updateAlias)
}

func TestRunUpdateCmd_Interactive_LookupError(t *testing.T) {
	fake := &fakeCommandService{getErr: errors.New("not found")}
	withFakeContainer(t, fake, nil)
	withTerminal(t, true)
	withScriptedEditor(t)

	err := RunUpdateCmd(UpdateCmdArgs{CurrentAlias: "missing"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "getting command")
	assert.Empty(t, fake.updateAlias)
}

func TestRunUpdateCmd_Interactive_ServiceError(t *testing.T) {
	fake := &fakeCommandService{getCmd: sampleCommand(), updateErr: errors.New("alias taken")}
	withFakeContainer(t, fake, nil)
	withTerminal(t, true)
	withScriptedEditor(t, saveText(commandTOML("ship", "make deploy", "ships it", "/srv", "", "{ A = '1' }", 30)))

	err := RunUpdateCmd(UpdateCmdArgs{CurrentAlias: "deploy"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "updating command")
	assert.Contains(t, err.Error(), "alias taken")
}
