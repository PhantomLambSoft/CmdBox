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

func TestTagToEditable(t *testing.T) {
	assert.Equal(t, editableTag{Name: "infra", Description: "servers"},
		tagToEditable(models.Tag{Name: "infra", Description: ptr("servers")}))
	assert.Equal(t, editableTag{Name: "infra"}, tagToEditable(models.Tag{Name: "infra"}))
}

func TestEditableToTag(t *testing.T) {
	original := editableTag{Name: "infra", Description: "servers"}
	cases := []struct {
		name    string
		edited  editableTag
		want    services.UpdateTagConfig
		wantErr string
	}{
		{name: "unchanged", edited: original},
		{name: "rename", edited: editableTag{Name: "ops", Description: "servers"}, want: services.UpdateTagConfig{NewName: ptr("ops")}},
		{name: "rename is trimmed", edited: editableTag{Name: "  ops ", Description: "servers"}, want: services.UpdateTagConfig{NewName: ptr("ops")}},
		{name: "padding only is not a rename", edited: editableTag{Name: " infra ", Description: "servers"}},
		{name: "description", edited: editableTag{Name: "infra", Description: "boxes"}, want: services.UpdateTagConfig{Description: ptr("boxes")}},
		{name: "description cleared", edited: editableTag{Name: "infra"}, want: services.UpdateTagConfig{Description: ptr("")}},
		{name: "both", edited: editableTag{Name: "ops", Description: "boxes"}, want: services.UpdateTagConfig{NewName: ptr("ops"), Description: ptr("boxes")}},
		{name: "blank name", edited: editableTag{Name: "  ", Description: "servers"}, wantErr: "name cannot be blank"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := editableToTag(original, c.edited)
			if c.wantErr != "" {
				assert.EqualError(t, err, c.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}

// --- editTagInteractive ---

func TestEditTagInteractive_LookupErrorDoesNotOpenEditor(t *testing.T) {
	fake := &fakeTagService{getErr: errors.New("not found")}
	se := withScriptedEditor(t)

	_, changed, err := editTagInteractive(fake, UpdateTagArgs{CurrentName: "infra"}, ui.Palette{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	assert.False(t, changed)
	assert.Equal(t, "infra", fake.getName)
	assert.Zero(t, se.selected)
}

func TestEditTagInteractive_SelectsEditorWithTitleAndMode(t *testing.T) {
	for _, external := range []bool{false, true} {
		fake := &fakeTagService{getTag: &models.Tag{Name: "infra"}}
		se := withScriptedEditor(t, keepText)

		_, _, err := editTagInteractive(fake, UpdateTagArgs{CurrentName: "infra", External: external}, ui.Palette{})
		require.NoError(t, err)
		assert.Equal(t, 1, se.selected)
		assert.Equal(t, external, se.external)
		assert.Equal(t, "Edit Tag: infra", se.title)
	}
}

func TestEditTagInteractive_OpensWithCurrentValues(t *testing.T) {
	fake := &fakeTagService{getTag: &models.Tag{Name: "infra", Description: ptr("servers")}}
	se := withScriptedEditor(t, keepText)

	_, _, err := editTagInteractive(fake, UpdateTagArgs{CurrentName: "infra"}, ui.Palette{})
	require.NoError(t, err)
	require.Len(t, se.inputs, 1)
	assert.Contains(t, se.inputs[0], "infra")
	assert.Contains(t, se.inputs[0], "servers")
}

func TestEditTagInteractive_Outcomes(t *testing.T) {
	cases := []struct {
		name        string
		step        editStep
		wantChanged bool
		wantCfg     services.UpdateTagConfig
		wantErr     error
	}{
		{name: "unchanged", step: keepText},
		{name: "comment only", step: addComment},
		{name: "same values reformatted", step: saveText("description = \"servers\"\nname = \"infra\"\n")},
		{name: "canceled", step: saveText(""), wantErr: ui.ErrEditCanceled},
		{name: "escape", step: failEdit(ui.ErrEditCanceled), wantErr: ui.ErrEditCanceled},
		{
			name:        "changed",
			step:        saveText("name = \"ops\"\ndescription = \"boxes\"\n"),
			wantChanged: true,
			wantCfg:     services.UpdateTagConfig{NewName: ptr("ops"), Description: ptr("boxes")},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeTagService{getTag: &models.Tag{Name: "infra", Description: ptr("servers")}}
			withScriptedEditor(t, c.step)

			cfg, changed, err := editTagInteractive(fake, UpdateTagArgs{CurrentName: "infra"}, ui.Palette{})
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

func TestEditTagInteractive_BlankNameReopensWithError(t *testing.T) {
	fake := &fakeTagService{getTag: &models.Tag{Name: "infra"}}
	se := withScriptedEditor(t,
		saveText("name = \"\"\ndescription = \"\"\n"),
		saveText("name = \"ops\"\ndescription = \"\"\n"),
	)

	cfg, changed, err := editTagInteractive(fake, UpdateTagArgs{CurrentName: "infra"}, ui.Palette{})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, ptr("ops"), cfg.NewName)
	require.Len(t, se.inputs, 2)
	assert.True(t, strings.HasPrefix(se.inputs[1], editErrorPrefix+"name cannot be blank"))
}

// --- RunUpdateTag interactive paths ---

func TestRunUpdateTag_NoFlags_Terminal_AppliesEdit(t *testing.T) {
	fake := &fakeTagService{
		getTag:    &models.Tag{Name: "infra"},
		updateTag: &models.Tag{Name: "ops"},
	}
	withFakeTagContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, saveText("name = \"ops\"\ndescription = \"\"\n"))

	out := captureStdout(t, func() {
		require.NoError(t, RunUpdateTag(UpdateTagArgs{CurrentName: "infra"}))
	})

	assert.Equal(t, 1, se.selected)
	assert.False(t, se.external)
	assert.Equal(t, "infra", fake.updateName)
	assert.Equal(t, services.UpdateTagConfig{NewName: ptr("ops")}, fake.updateInput)
	assert.Contains(t, out, "ops")
}

func TestRunUpdateTag_ExternalFlagIsForwarded(t *testing.T) {
	fake := &fakeTagService{getTag: &models.Tag{Name: "infra"}}
	withFakeTagContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, keepText)

	captureStdout(t, func() {
		require.NoError(t, RunUpdateTag(UpdateTagArgs{CurrentName: "infra", External: true}))
	})
	assert.True(t, se.external)
}

func TestRunUpdateTag_EditModeOverridesFieldFlags(t *testing.T) {
	fake := &fakeTagService{
		getTag:    &models.Tag{Name: "infra"},
		updateTag: &models.Tag{Name: "edited"},
	}
	withFakeTagContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, saveText("name = \"edited\"\ndescription = \"\"\n"))

	captureStdout(t, func() {
		require.NoError(t, RunUpdateTag(UpdateTagArgs{CurrentName: "infra", NewName: "fromflag", EditMode: true}))
	})

	assert.Equal(t, 1, se.selected)
	assert.Equal(t, ptr("edited"), fake.updateInput.NewName, "editor result should be used, not the flag")
}

func TestRunUpdateTag_EditMode_NotTerminal_Errors(t *testing.T) {
	fake := &fakeTagService{}
	withFakeTagContainer(t, fake, nil)
	withTerminal(t, false)
	se := withScriptedEditor(t)

	err := RunUpdateTag(UpdateTagArgs{CurrentName: "infra", NewName: "x", EditMode: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nothing to update")
	assert.Zero(t, se.selected)
	assert.Empty(t, fake.updateName)
}

func TestRunUpdateTag_FieldFlagsSkipEditorEvenInTerminal(t *testing.T) {
	fake := &fakeTagService{updateTag: &models.Tag{Name: "ops"}}
	withFakeTagContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t)

	captureStdout(t, func() {
		require.NoError(t, RunUpdateTag(UpdateTagArgs{CurrentName: "infra", NewName: "ops"}))
	})

	assert.Zero(t, se.selected)
	assert.Equal(t, ptr("ops"), fake.updateInput.NewName)
}

func TestRunUpdateTag_Interactive_NoUpdateOutcomes(t *testing.T) {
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
			fake := &fakeTagService{getTag: &models.Tag{Name: "infra"}, updateTag: &models.Tag{Name: "infra"}}
			withFakeTagContainer(t, fake, nil)
			withTerminal(t, true)
			withScriptedEditor(t, c.step)

			out := captureStdout(t, func() {
				require.NoError(t, RunUpdateTag(UpdateTagArgs{CurrentName: "infra"}))
			})
			assert.Contains(t, out, c.wantOut)
			// The fake returns a value from Update so a regression fails here rather than panicking.
			assert.Empty(t, fake.updateName, "service should not be called")
		})
	}
}

func TestRunUpdateTag_Interactive_EditorErrorIsReturned(t *testing.T) {
	fake := &fakeTagService{getTag: &models.Tag{Name: "infra"}}
	withFakeTagContainer(t, fake, nil)
	withTerminal(t, true)
	boom := errors.New("editor crashed")
	withScriptedEditor(t, failEdit(boom))

	err := RunUpdateTag(UpdateTagArgs{CurrentName: "infra"})
	assert.ErrorIs(t, err, boom)
	assert.Empty(t, fake.updateName)
}

func TestRunUpdateTag_Interactive_LookupError(t *testing.T) {
	fake := &fakeTagService{getErr: errors.New("not found")}
	withFakeTagContainer(t, fake, nil)
	withTerminal(t, true)
	withScriptedEditor(t)

	err := RunUpdateTag(UpdateTagArgs{CurrentName: "missing"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	assert.Empty(t, fake.updateName)
}

func TestRunUpdateTag_Interactive_ServiceError(t *testing.T) {
	fake := &fakeTagService{getTag: &models.Tag{Name: "infra"}, updateErr: errors.New("name taken")}
	withFakeTagContainer(t, fake, nil)
	withTerminal(t, true)
	withScriptedEditor(t, saveText("name = \"ops\"\ndescription = \"\"\n"))

	err := RunUpdateTag(UpdateTagArgs{CurrentName: "infra"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "updating tag")
	assert.Contains(t, err.Error(), "name taken")
}
