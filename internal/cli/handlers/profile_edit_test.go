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

func TestProfileToEditable(t *testing.T) {
	assert.Equal(t, editableProfile{Name: "work", Description: "day job"},
		profileToEditable(models.Profile{Name: "work", Description: ptr("day job")}))
	assert.Equal(t, editableProfile{Name: "work"}, profileToEditable(models.Profile{Name: "work"}))
}

func TestEditableToProfile(t *testing.T) {
	original := editableProfile{Name: "work", Description: "day job"}
	cases := []struct {
		name    string
		edited  editableProfile
		want    services.UpdateProfileConfig
		wantErr string
	}{
		{name: "unchanged", edited: original},
		{name: "padding only", edited: editableProfile{Name: " work ", Description: " day job "}},
		{name: "rename", edited: editableProfile{Name: "office", Description: "day job"}, want: services.UpdateProfileConfig{NewName: ptr("office")}},
		{name: "rename is trimmed", edited: editableProfile{Name: " office ", Description: "day job"}, want: services.UpdateProfileConfig{NewName: ptr("office")}},
		{name: "description", edited: editableProfile{Name: "work", Description: "night job"}, want: services.UpdateProfileConfig{Description: ptr("night job")}},
		{name: "description is trimmed", edited: editableProfile{Name: "work", Description: " night job\n"}, want: services.UpdateProfileConfig{Description: ptr("night job")}},
		{name: "description cleared", edited: editableProfile{Name: "work"}, want: services.UpdateProfileConfig{Description: ptr("")}},
		{name: "blank name", edited: editableProfile{Name: "", Description: "day job"}, wantErr: "name cannot be blank"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := editableToProfile(original, c.edited)
			if c.wantErr != "" {
				assert.EqualError(t, err, c.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}

// --- editProfileInteractive ---

func TestEditProfileInteractive_LookupErrorDoesNotOpenEditor(t *testing.T) {
	fake := &fakeProfileService{getErr: errors.New("not found")}
	se := withScriptedEditor(t)

	_, changed, err := editProfileInteractive(fake, UpdateProfileArgs{CurrentName: "work"}, ui.Palette{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "getting profile")
	assert.Contains(t, err.Error(), "not found")
	assert.False(t, changed)
	assert.Equal(t, "work", fake.getName)
	assert.Zero(t, se.selected)
}

func TestEditProfileInteractive_SelectsEditorWithTitleAndMode(t *testing.T) {
	for _, external := range []bool{false, true} {
		fake := &fakeProfileService{getProf: &models.Profile{Name: "work"}}
		se := withScriptedEditor(t, keepText)

		_, _, err := editProfileInteractive(fake, UpdateProfileArgs{CurrentName: "work", External: external}, ui.Palette{})
		require.NoError(t, err)
		assert.Equal(t, 1, se.selected)
		assert.Equal(t, external, se.external)
		assert.Equal(t, "Edit Profile: work", se.title)
	}
}

func TestEditProfileInteractive_Outcomes(t *testing.T) {
	cases := []struct {
		name        string
		step        editStep
		wantChanged bool
		wantCfg     services.UpdateProfileConfig
		wantErr     error
	}{
		{name: "unchanged", step: keepText},
		{name: "comment only", step: addComment},
		{name: "same values reformatted", step: saveText("description = \"day job\"\nname = \"work\"\n")},
		{name: "description padding only", step: saveText("name = \"work\"\ndescription = \"  day job  \"\n")},
		{name: "canceled", step: saveText(""), wantErr: ui.ErrEditCanceled},
		{name: "escape", step: failEdit(ui.ErrEditCanceled), wantErr: ui.ErrEditCanceled},
		{
			name:        "changed",
			step:        saveText("name = \"office\"\ndescription = \"night job\"\n"),
			wantChanged: true,
			wantCfg:     services.UpdateProfileConfig{NewName: ptr("office"), Description: ptr("night job")},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeProfileService{getProf: &models.Profile{Name: "work", Description: ptr("day job")}}
			withScriptedEditor(t, c.step)

			cfg, changed, err := editProfileInteractive(fake, UpdateProfileArgs{CurrentName: "work"}, ui.Palette{})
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

func TestEditProfileInteractive_BlankNameReopensWithError(t *testing.T) {
	fake := &fakeProfileService{getProf: &models.Profile{Name: "work"}}
	se := withScriptedEditor(t,
		saveText("name = \"\"\ndescription = \"\"\n"),
		saveText("name = \"office\"\ndescription = \"\"\n"),
	)

	cfg, changed, err := editProfileInteractive(fake, UpdateProfileArgs{CurrentName: "work"}, ui.Palette{})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, ptr("office"), cfg.NewName)
	require.Len(t, se.inputs, 2)
	assert.True(t, strings.HasPrefix(se.inputs[1], editErrorPrefix+"name cannot be blank"))
}

// --- RunUpdateProfile interactive paths ---

func TestRunUpdateProfile_NoFlags_Terminal_AppliesEdit(t *testing.T) {
	fake := &fakeProfileService{
		getProf:    &models.Profile{Name: "work"},
		updateProf: &models.Profile{Name: "office"},
	}
	withFakeProfileContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, saveText("name = \"office\"\ndescription = \"\"\n"))

	out := captureStdout(t, func() {
		require.NoError(t, RunUpdateProfile(UpdateProfileArgs{CurrentName: "work"}))
	})

	assert.Equal(t, 1, se.selected)
	assert.Equal(t, "work", fake.updateName)
	assert.Equal(t, services.UpdateProfileConfig{NewName: ptr("office")}, fake.updateInput)
	assert.Contains(t, out, "office")
}

func TestRunUpdateProfile_ExternalFlagIsForwarded(t *testing.T) {
	fake := &fakeProfileService{getProf: &models.Profile{Name: "work"}}
	withFakeProfileContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, keepText)

	captureStdout(t, func() {
		require.NoError(t, RunUpdateProfile(UpdateProfileArgs{CurrentName: "work", External: true}))
	})
	assert.True(t, se.external)
}

func TestRunUpdateProfile_EditModeOverridesFieldFlags(t *testing.T) {
	fake := &fakeProfileService{
		getProf:    &models.Profile{Name: "work"},
		updateProf: &models.Profile{Name: "edited"},
	}
	withFakeProfileContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t, saveText("name = \"edited\"\ndescription = \"\"\n"))

	captureStdout(t, func() {
		require.NoError(t, RunUpdateProfile(UpdateProfileArgs{CurrentName: "work", NewName: "fromflag", EditMode: true}))
	})

	assert.Equal(t, 1, se.selected)
	assert.Equal(t, ptr("edited"), fake.updateInput.NewName)
}

func TestRunUpdateProfile_EditMode_NotTerminal_Errors(t *testing.T) {
	fake := &fakeProfileService{}
	withFakeProfileContainer(t, fake, nil)
	withTerminal(t, false)
	se := withScriptedEditor(t)

	err := RunUpdateProfile(UpdateProfileArgs{CurrentName: "work", NewName: "x", EditMode: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nothing to update")
	assert.Zero(t, se.selected)
	assert.Empty(t, fake.updateName)
}

func TestRunUpdateProfile_FieldFlagsSkipEditorEvenInTerminal(t *testing.T) {
	fake := &fakeProfileService{updateProf: &models.Profile{Name: "office"}}
	withFakeProfileContainer(t, fake, nil)
	withTerminal(t, true)
	se := withScriptedEditor(t)

	captureStdout(t, func() {
		require.NoError(t, RunUpdateProfile(UpdateProfileArgs{CurrentName: "work", NewName: "office"}))
	})

	assert.Zero(t, se.selected)
	assert.Equal(t, ptr("office"), fake.updateInput.NewName)
}

func TestRunUpdateProfile_Interactive_NoUpdateOutcomes(t *testing.T) {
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
			fake := &fakeProfileService{getProf: &models.Profile{Name: "work"}, updateProf: &models.Profile{Name: "work"}}
			withFakeProfileContainer(t, fake, nil)
			withTerminal(t, true)
			withScriptedEditor(t, c.step)

			out := captureStdout(t, func() {
				require.NoError(t, RunUpdateProfile(UpdateProfileArgs{CurrentName: "work"}))
			})
			assert.Contains(t, out, c.wantOut)
			// The fake returns a value from Update so a regression fails here rather than panicking.
			assert.Empty(t, fake.updateName, "service should not be called")
		})
	}
}

func TestRunUpdateProfile_Interactive_EditorErrorIsReturned(t *testing.T) {
	fake := &fakeProfileService{getProf: &models.Profile{Name: "work"}}
	withFakeProfileContainer(t, fake, nil)
	withTerminal(t, true)
	boom := errors.New("editor crashed")
	withScriptedEditor(t, failEdit(boom))

	err := RunUpdateProfile(UpdateProfileArgs{CurrentName: "work"})
	assert.ErrorIs(t, err, boom)
	assert.Empty(t, fake.updateName)
}

func TestRunUpdateProfile_Interactive_LookupError(t *testing.T) {
	fake := &fakeProfileService{getErr: errors.New("not found")}
	withFakeProfileContainer(t, fake, nil)
	withTerminal(t, true)
	withScriptedEditor(t)

	err := RunUpdateProfile(UpdateProfileArgs{CurrentName: "missing"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "getting profile")
	assert.Empty(t, fake.updateName)
}

func TestRunUpdateProfile_Interactive_ServiceError(t *testing.T) {
	fake := &fakeProfileService{getProf: &models.Profile{Name: "work"}, updateErr: errors.New("name taken")}
	withFakeProfileContainer(t, fake, nil)
	withTerminal(t, true)
	withScriptedEditor(t, saveText("name = \"office\"\ndescription = \"\"\n"))

	err := RunUpdateProfile(UpdateProfileArgs{CurrentName: "work"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "updating profile")
	assert.Contains(t, err.Error(), "name taken")
}
