package handlers

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/PhantomLambSoft/CmdBox/internal/cli/ui"
	"github.com/PhantomLambSoft/CmdBox/internal/models"
	"github.com/PhantomLambSoft/CmdBox/internal/services"
)

// editableProfile is the TOML shape a profile takes while open in an editor.
type editableProfile struct {
	Name        string `toml:"name"`
	Description string `toml:"description"`
}

func profileToEditable(p models.Profile) editableProfile {
	return editableProfile{
		Name:        p.Name,
		Description: deref(p.Description),
	}
}

func editableToProfile(original, edited editableProfile) (services.UpdateProfileConfig, error) {
	var cfg services.UpdateProfileConfig

	name := strings.TrimSpace(edited.Name)
	if name == "" {
		return cfg, errors.New("name cannot be blank")
	}
	if name != original.Name {
		cfg.NewName = &name
	}

	description := strings.TrimSpace(edited.Description)
	if description != original.Description {
		cfg.Description = &description
	}
	return cfg, nil
}

func editProfileInteractive(
	service services.ProfileService, args UpdateProfileArgs, palette ui.Palette,
) (services.UpdateProfileConfig, bool, error) {
	profile, err := service.GetProfile(args.CurrentName)
	if err != nil {
		return services.UpdateProfileConfig{}, false, fmt.Errorf("getting profile: %w", err)
	}

	original := profileToEditable(*profile)
	edit := selectEditor(args.External, "Edit Profile: "+args.CurrentName, palette)
	validate := func(e editableProfile) error {
		_, err := editableToProfile(original, e)
		return err
	}

	edited, changed, err := editAsTOML(original, edit, validate)
	if err != nil || !changed {
		return services.UpdateProfileConfig{}, false, err
	}

	cfg, err := editableToProfile(original, edited)
	if err != nil {
		return services.UpdateProfileConfig{}, false, err
	}

	if reflect.DeepEqual(cfg, services.UpdateProfileConfig{}) {
		return services.UpdateProfileConfig{}, false, nil
	}

	return cfg, true, nil
}
