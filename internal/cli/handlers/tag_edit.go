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

// editableTag is the TOML shape a tag takes while open in an editor.
type editableTag struct {
	Name        string `toml:"name"`
	Description string `toml:"description"`
}

func tagToEditable(t models.Tag) editableTag {
	return editableTag{
		Name:        t.Name,
		Description: deref(t.Description),
	}
}

func editableToTag(original, edited editableTag) (services.UpdateTagConfig, error) {
	var cfg services.UpdateTagConfig

	name := strings.TrimSpace(edited.Name)
	if name == "" {
		return cfg, errors.New("name cannot be blank")
	}
	if name != original.Name {
		cfg.NewName = &name
	}

	description := strings.TrimSpace(edited.Description)
	if edited.Description != original.Description {
		cfg.Description = &description
	}

	return cfg, nil
}

func editTagInteractive(
	service services.TagService,
	args UpdateTagArgs,
	palette ui.Palette,
) (services.UpdateTagConfig, bool, error) {
	tag, err := service.GetTag(args.CurrentName)
	if err != nil {
		return services.UpdateTagConfig{}, false, fmt.Errorf("getting tag: %w", err)
	}

	original := tagToEditable(*tag)
	edit := selectEditor(args.External, "Edit Tag: "+tag.Name, palette)
	validate := func(e editableTag) error {
		_, err := editableToTag(original, e)
		return err
	}

	edited, changed, err := editAsTOML(original, edit, validate)
	if err != nil || !changed {
		return services.UpdateTagConfig{}, false, err
	}

	cfg, err := editableToTag(original, edited)
	if err != nil {
		return services.UpdateTagConfig{}, false, err
	}

	if reflect.DeepEqual(cfg, services.UpdateTagConfig{}) {
		return cfg, false, nil
	}
	return cfg, true, nil
}
