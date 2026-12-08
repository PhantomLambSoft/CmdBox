package handlers

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PhantomLambSoft/CmdBox/internal/cli/ui"
	"github.com/PhantomLambSoft/CmdBox/internal/models"
	"github.com/PhantomLambSoft/CmdBox/internal/services"
)

// --- conversions ---

func TestVariableToEditable(t *testing.T) {
	assert.Equal(t, editableVariable{Name: "HOST", Value: "example.com"},
		variableToEditable(models.Variable{Name: "HOST", Value: "example.com"}))
}

func TestEditableToVariable(t *testing.T) {
	original := editableVariable{Name: "HOST", Value: "example.com"}
	cases := []struct {
		name    string
		edited  editableVariable
		want    services.UpdateVariableConfig
		wantErr string
	}{
		{name: "unchanged", edited: original},
		{name: "padding only", edited: editableVariable{Name: " HOST ", Value: " example.com "}},
		{name: "rename", edited: editableVariable{Name: "SERVER", Value: "example.com"}, want: services.UpdateVariableConfig{NewName: ptr("SERVER")}},
		{name: "rename is trimmed", edited: editableVariable{Name: " SERVER ", Value: "example.com"}, want: services.UpdateVariableConfig{NewName: ptr("SERVER")}},
		{name: "value", edited: editableVariable{Name: "HOST", Value: "example.org"}, want: services.UpdateVariableConfig{Value: ptr("example.org")}},
		{name: "value is trimmed", edited: editableVariable{Name: "HOST", Value: "  example.org\n"}, want: services.UpdateVariableConfig{Value: ptr("example.org")}},
		{name: "both", edited: editableVariable{Name: "SERVER", Value: "example.org"}, want: services.UpdateVariableConfig{NewName: ptr("SERVER"), Value: ptr("example.org")}},
		{name: "blank name", edited: editableVariable{Name: " ", Value: "example.com"}, wantErr: "name cannot be blank"},
		{name: "blank value", edited: editableVariable{Name: "HOST", Value: "  "}, wantErr: "value cannot be blank"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := editableToVariable(original, c.edited)
			if c.wantErr != "" {
				assert.EqualError(t, err, c.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}

// --- editVariableInteractive ---

func TestEditVariableInteractive_LookupErrorDoesNotOpenEditor(t *testing.T) {
	fake := &fakeVariableService{getErr: errors.New("not found")}
	se := withScriptedEditor(t)

	_, changed, err := editVariableInteractive(fake, UpdateVarArgs{CurrentName: "HOST", Profile: "work"}, ui.Palette{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "getting variable")
	assert.Contains(t, err.Error(), "not found")
	assert.False(t, changed)
	assert.Zero(t, se.selected)
}

func TestEditVariableInteractive_LooksUpInProfile(t *testing.T) {
	fake := &fakeVariableService{getVar: &models.Variable{Name: "HOST", Value: "x"}}
	withScriptedEditor(t, keepText)

	_, _, err := editVariableInteractive(fake, UpdateVarArgs{CurrentName: "HOST", Profile: "work"}, ui.Palette{})
	require.NoError(t, err)
	assert.Equal(t, "HOST", fake.getName)
	require.NotNil(t, fake.getProfile)
	assert.Equal(t, "work", *fake.getProfile)
}

func TestEditVariableInteractive_NoProfilePassesNil(t *testing.T) {
	fake := &fakeVariableService{getVar: &models.Variable{Name: "HOST", Value: "x"}}
	withScriptedEditor(t, keepText)

	_, _, err := editVariableInteractive(fake, UpdateVarArgs{CurrentName: "HOST"}, ui.Palette{})
	require.NoError(t, err)
	assert.Nil(t, fake.getProfile)
}

func TestEditVariableInteractive_SelectsEditorWithTitleAndMode(t *testing.T) {
	for _, external := range []bool{false, true} {
		fake := &fakeVariableService{getVar: &models.Variable{Name: "HOST", Value: "x"}}
		se := withScriptedEditor(t, keepText)

		_, _, err := editVariableInteractive(fake, UpdateVarArgs{CurrentName: "HOST", External: external}, ui.Palette{})
		require.NoError(t, err)
		assert.Equal(t, 1, se.selected)
		assert.Equal(t, external, se.external)
		assert.Equal(t, "Edit Variable: HOST", se.title)
	}
}

func TestEditVariableInteractive_Outcomes(t *testing.T) {
	cases := []struct {
		name        string
		step        editStep
		wantChanged bool
		wantCfg     services.UpdateVariableConfig
		wantErr     error
	}{
		{name: "unchanged", step: keepText},
		{name: "comment only", step: addComment},
		{name: "same values reformatted", step: saveText("value = \"example.com\"\nname = \"HOST\"\n")},
		{name: "canceled", step: saveText(""), wantErr: ui.ErrEditCanceled},
		{name: "escape", step: failEdit(ui.ErrEditCanceled), wantErr: ui.ErrEditCanceled},
		{
			name:        "changed",
			step:        saveText("name = \"SERVER\"\nvalue = \"example.org\"\n"),
			wantChanged: true,
			wantCfg:     services.UpdateVariableConfig{NewName: ptr("SERVER"), Value: ptr("example.org")},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeVariableService{getVar: &models.Variable{Name: "HOST", Value: "example.com"}}
			withScriptedEditor(t, c.step)

			cfg, changed, err := editVariableInteractive(fake, UpdateVarArgs{CurrentName: "HOST"}, ui.Palette{})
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

func TestEditVariableInteractive_BlankValueReopensWithError(t *testing.T) {
	fake := &fakeVariableService{getVar: &models.Variable{Name: "HOST", Value: "example.com"}}
	se := withScriptedEditor(t,
		saveText("name = \"HOST\"\nvalue = \"\"\n"),
		saveText("name = \"HOST\"\nvalue = \"example.org\"\n"),
	)

	cfg, changed, err := editVariableInteractive(fake, UpdateVarArgs{CurrentName: "HOST"}, ui.Palette{})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, ptr("example.org"), cfg.Value)
	require.Len(t, se.inputs, 2)
	assert.True(t, strings.HasPrefix(se.inputs[1], editErrorPrefix+"value cannot be blank"))
}

// --- RunUpdateVar interactive paths ---

func TestRunUpdateVar_NoFlags_Terminal_AppliesEdit(t *testing.T) {
	fake := &fakeVariableService{
		getVar:    &models.Variable{Name: "HOST", Value: "example.com"},
		updateVar: &models.Variable{Name: "HOST", Value: "example.org"},
	}
	withFakeVariableContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, saveText("name = \"HOST\"\nvalue = \"example.org\"\n"))

	out := captureStdout(t, func() {
		require.NoError(t, RunUpdateVar(UpdateVarArgs{CurrentName: "HOST", Profile: "work"}))
	})

	assert.Equal(t, 1, se.selected)
	assert.Equal(t, "HOST", fake.updateName)
	require.NotNil(t, fake.updateProfile)
	assert.Equal(t, "work", *fake.updateProfile)
	assert.Equal(t, services.UpdateVariableConfig{Value: ptr("example.org")}, fake.updateInput)
	assert.Contains(t, out, "HOST")
}

func TestRunUpdateVar_ExternalFlagIsForwarded(t *testing.T) {
	fake := &fakeVariableService{getVar: &models.Variable{Name: "HOST", Value: "x"}}
	withFakeVariableContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, keepText)

	captureStdout(t, func() {
		require.NoError(t, RunUpdateVar(UpdateVarArgs{CurrentName: "HOST", External: true}))
	})
	assert.True(t, se.external)
}

func TestRunUpdateVar_EditModeOverridesFieldFlags(t *testing.T) {
	fake := &fakeVariableService{
		getVar:    &models.Variable{Name: "HOST", Value: "x"},
		updateVar: &models.Variable{Name: "HOST", Value: "edited"},
	}
	withFakeVariableContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, saveText("name = \"HOST\"\nvalue = \"edited\"\n"))

	captureStdout(t, func() {
		require.NoError(t, RunUpdateVar(UpdateVarArgs{CurrentName: "HOST", NewValue: "fromflag", HasValue: true, EditMode: true}))
	})

	assert.Equal(t, 1, se.selected)
	assert.Equal(t, services.UpdateVariableConfig{Value: ptr("edited")}, fake.updateInput)
}

func TestRunUpdateVar_EditMode_NotTerminal_Errors(t *testing.T) {
	fake := &fakeVariableService{}
	withFakeVariableContainer(t, fake, nil)
	withTerminal(t, false)
	se := withScriptedEditor(t)

	err := RunUpdateVar(UpdateVarArgs{CurrentName: "HOST", NewValue: "x", HasValue: true, EditMode: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nothing to update")
	assert.Zero(t, se.selected)
	assert.Empty(t, fake.updateName)
}

func TestRunUpdateVar_FieldFlagsSkipEditorEvenInTerminal(t *testing.T) {
	fake := &fakeVariableService{updateVar: &models.Variable{Name: "HOST"}}
	withFakeVariableContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t)

	captureStdout(t, func() {
		require.NoError(t, RunUpdateVar(UpdateVarArgs{CurrentName: "HOST", NewValue: "v", HasValue: true}))
	})

	assert.Zero(t, se.selected)
	assert.Equal(t, ptr("v"), fake.updateInput.Value)
}

func TestRunUpdateVar_Interactive_NoUpdateOutcomes(t *testing.T) {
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
			fake := &fakeVariableService{getVar: &models.Variable{Name: "HOST", Value: "x"}, updateVar: &models.Variable{Name: "HOST"}}
			withFakeVariableContainer(t, fake, nil)
			withTerminal(t, true)
			withScriptedEditor(t, c.step)

			out := captureStdout(t, func() {
				require.NoError(t, RunUpdateVar(UpdateVarArgs{CurrentName: "HOST"}))
			})
			assert.Contains(t, out, c.wantOut)
			// The fake returns a value from Update so a regression fails here rather than panicking.
			assert.Empty(t, fake.updateName, "service should not be called")
		})
	}
}

func TestRunUpdateVar_Interactive_EditorErrorIsReturned(t *testing.T) {
	fake := &fakeVariableService{getVar: &models.Variable{Name: "HOST", Value: "x"}}
	withFakeVariableContainer(t, fake, nil)
	withTerminal(t, true)
	boom := errors.New("editor crashed")
	withScriptedEditor(t, failEdit(boom))

	err := RunUpdateVar(UpdateVarArgs{CurrentName: "HOST"})
	assert.ErrorIs(t, err, boom)
	assert.Empty(t, fake.updateName)
}

func TestRunUpdateVar_Interactive_LookupError(t *testing.T) {
	fake := &fakeVariableService{getErr: errors.New("not found")}
	withFakeVariableContainer(t, fake, nil)
	withTerminal(t, true)
	withScriptedEditor(t)

	err := RunUpdateVar(UpdateVarArgs{CurrentName: "missing"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "getting variable")
	assert.Empty(t, fake.updateName)
}

func TestRunUpdateVar_Interactive_ServiceError(t *testing.T) {
	fake := &fakeVariableService{getVar: &models.Variable{Name: "HOST", Value: "x"}, updateErr: errors.New("name taken")}
	withFakeVariableContainer(t, fake, nil)
	withTerminal(t, true)
	withScriptedEditor(t, saveText("name = \"SERVER\"\nvalue = \"x\"\n"))

	err := RunUpdateVar(UpdateVarArgs{CurrentName: "HOST"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "updating variable")
	assert.Contains(t, err.Error(), "name taken")
}
