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

// editableVariable is the TOML shape a variable takes while open in an editor.
type editableVariable struct {
	Name  string `toml:"name"`
	Value string `toml:"value"`
}

func variableToEditable(v models.Variable) editableVariable {
	return editableVariable{
		Name:  v.Name,
		Value: v.Value,
	}
}

func editableToVariable(original, edited editableVariable) (services.UpdateVariableConfig, error) {
	var cfg services.UpdateVariableConfig

	name := strings.TrimSpace(edited.Name)
	if name == "" {
		return cfg, errors.New("name cannot be blank")
	}
	if name != original.Name {
		cfg.NewName = &name
	}

	value := strings.TrimSpace(edited.Value)
	if value == "" {
		return cfg, errors.New("value cannot be blank")
	}
	if value != original.Value {
		cfg.Value = &value
	}
	return cfg, nil
}

func editVariableInteractive(
	service services.VariableService, args UpdateVarArgs, palette ui.Palette,
) (services.UpdateVariableConfig, bool, error) {
	variable, err := service.GetVariable(args.CurrentName, stringOrNil(args.Profile))
	if err != nil {
		return services.UpdateVariableConfig{}, false, fmt.Errorf("getting variable: %w", err)
	}

	original := variableToEditable(*variable)
	edit := selectEditor(args.External, "Edit Variable: "+args.CurrentName, palette)
	validate := func(e editableVariable) error {
		_, err := editableToVariable(original, e)
		return err
	}

	edited, changed, err := editAsTOML(original, edit, validate)
	if err != nil || !changed {
		return services.UpdateVariableConfig{}, false, err
	}

	cfg, err := editableToVariable(original, edited)
	if err != nil {
		return services.UpdateVariableConfig{}, false, err
	}

	if reflect.DeepEqual(cfg, services.UpdateVariableConfig{}) {
		return services.UpdateVariableConfig{}, false, nil
	}
	return cfg, true, nil
}
