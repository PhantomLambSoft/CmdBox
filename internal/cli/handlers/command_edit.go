package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"

	"github.com/PhantomLambSoft/CmdBox/internal/cli/ui"
	"github.com/PhantomLambSoft/CmdBox/internal/models"
	"github.com/PhantomLambSoft/CmdBox/internal/services"
)

// editableCommand is the TOML shape a command takes while open in an editor.
type editableCommand struct {
	Alias       string            `toml:"alias"`
	Template    string            `toml:"template"`
	Description string            `toml:"description" comment:"Blank to clear"`
	Cwd         string            `toml:"cwd" comment:"Blank to clear"`
	Shell       string            `toml:"shell" comment:"Blank to use the settings default"`
	Env         map[string]string `toml:"env,inline" comment:"Example: { API_KEY = 'abc', DEBUG = '1' }  Use {} to clear"`
	Timeout     int               `toml:"timeout" comment:"0 for no timeout"`
}

func commandToEditable(c models.Command) (editableCommand, error) {
	env, err := decodeStoredEnv(c.Env)
	if err != nil {
		return editableCommand{}, err
	}
	return editableCommand{
		Alias:       c.Alias,
		Template:    c.Template,
		Description: deref(c.Description),
		Cwd:         deref(c.Cwd),
		Shell:       deref(c.Shell),
		Env:         env,
		Timeout:     deref(c.Timeout),
	}, nil
}

func editableToCommand(original, edited editableCommand) (services.UpdateCommandConfig, error) {
	var cfg services.UpdateCommandConfig

	alias := strings.TrimSpace(edited.Alias)
	if alias == "" {
		return cfg, errors.New("alias cannot be blank")
	}
	if alias != original.Alias {
		cfg.NewAlias = &alias
	}

	if strings.TrimSpace(edited.Template) == "" {
		return cfg, errors.New("template cannot be blank")
	}
	if edited.Template != original.Template {
		t := edited.Template
		cfg.Template = &t
	}

	description := strings.TrimSpace(edited.Description)
	if description != original.Description {
		cfg.Description = &description
	}

	if edited.Timeout < 0 {
		return cfg, errors.New("timeout cannot be negative")
	}

	setOrClear(original.Cwd, edited.Cwd, &cfg.Cwd, &cfg.ClearCwd)
	setOrClear(original.Shell, edited.Shell, &cfg.Shell, &cfg.ClearShell)

	if !maps.Equal(original.Env, edited.Env) {
		if len(edited.Env) == 0 {
			cfg.ClearEnv = true
		} else {
			cfg.Env = edited.Env
		}
	}

	if edited.Timeout != original.Timeout {
		if edited.Timeout == 0 {
			cfg.ClearTimeout = true
		} else {
			t := edited.Timeout
			cfg.Timeout = &t
		}
	}

	return cfg, nil
}

// editCommandInteractive opens the command in an editor and returns the resulting update config.
func editCommandInteractive(
	service services.CommandService,
	args UpdateCmdArgs,
	palette ui.Palette,
) (services.UpdateCommandConfig, bool, error) {
	cmd, err := service.GetCommand(args.CurrentAlias, stringOrNil(args.Profile))
	if err != nil {
		return services.UpdateCommandConfig{}, false, fmt.Errorf("getting command: %w", err)
	}

	original, err := commandToEditable(*cmd)
	if err != nil {
		return services.UpdateCommandConfig{}, false, err
	}

	edit := selectEditor(args.External, "Edit Command: "+cmd.Alias, palette)
	validate := func(e editableCommand) error {
		_, err := editableToCommand(original, e)
		return err
	}

	edited, changed, err := editAsTOML(original, edit, validate)
	if err != nil || !changed {
		return services.UpdateCommandConfig{}, false, err
	}

	cfg, err := editableToCommand(original, edited)
	if err != nil {
		return services.UpdateCommandConfig{}, false, err
	}
	// Text changed but values didn't (reformatting, edited comments).
	if reflect.DeepEqual(cfg, services.UpdateCommandConfig{}) {
		return cfg, false, nil
	}
	return cfg, true, nil
}

func decodeStoredEnv(stored *string) (map[string]string, error) {
	env := map[string]string{}
	if stored == nil || *stored == "" {
		return env, nil
	}
	if err := json.Unmarshal([]byte(*stored), &env); err != nil {
		return nil, fmt.Errorf("decoding stored environment: %s", err)
	}
	return env, nil
}
