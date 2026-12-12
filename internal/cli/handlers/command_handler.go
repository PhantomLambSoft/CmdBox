package handlers

import (
	"errors"
	"fmt"
	"strings"

	"github.com/PhantomLambSoft/CmdBox/internal/cli/ui"
	"github.com/PhantomLambSoft/CmdBox/internal/cli/ui/presenters"
	"github.com/PhantomLambSoft/CmdBox/internal/container"
	"github.com/PhantomLambSoft/CmdBox/internal/services"
)

type AddCmdArgs struct {
	Alias                string
	Template             string
	HasTemplate          bool
	Description          string
	HasDescription       bool
	PromptForDescription *bool
	Interactive          bool
	Cwd                  string
	Shell                string
	Env                  []string // raw "key=value,key=value" entries, to be parsed in handler
	Timeout              int
	HasTimeout           bool
	Profile              string
}

type UpdateCmdArgs struct {
	CurrentAlias   string
	NewAlias       string
	Template       string
	HasTemplate    bool
	Description    string
	HasDescription bool
	Cwd            string
	HasCwd         bool
	ClearCwd       bool
	Shell          string
	HasShell       bool
	ClearShell     bool
	Env            []string
	HasEnv         bool
	ClearEnv       bool
	Timeout        int
	HasTimeout     bool
	ClearTimeout   bool
	EditMode       bool
	Profile        string
	External       bool
}

func (a UpdateCmdArgs) hasFieldFlags() bool {
	return a.NewAlias != "" || a.HasTemplate || a.HasDescription ||
		a.HasCwd || a.ClearCwd || a.HasShell || a.ClearShell ||
		a.HasEnv || a.ClearEnv || a.HasTimeout || a.ClearTimeout
}

func (a UpdateCmdArgs) toUpdateConfig() (services.UpdateCommandConfig, error) {
	input := services.UpdateCommandConfig{
		ClearCwd:     a.ClearCwd,
		ClearShell:   a.ClearShell,
		ClearEnv:     a.ClearEnv,
		ClearTimeout: a.ClearTimeout,
	}
	if a.NewAlias != "" {
		input.NewAlias = &a.NewAlias
	}
	if a.HasTemplate {
		input.Template = &a.Template
	}
	if a.HasDescription {
		input.Description = &a.Description
	}
	if a.HasCwd {
		input.Cwd = &a.Cwd
	}
	if a.HasShell {
		input.Shell = &a.Shell
	}
	if a.HasTimeout {
		input.Timeout = &a.Timeout
	}
	if a.HasEnv {
		env, err := parseEnvPairs(a.Env)
		if err != nil {
			return services.UpdateCommandConfig{}, err
		}
		input.Env = env
	}
	return input, nil
}

type ListCmdArgs struct {
	ListParams
	Tags []string
}

type SearchCmdArgs struct {
	SearchParams
}

type DeleteCmdArgs struct {
	Alias   string
	Profile string
}

type MoveCmdArgs struct {
	Alias             string
	TargetProfileName string
	ProfileName       string
}

type CopyCmdArgs struct {
	Alias             string
	NewAlias          string
	TargetProfileName string
	ProfileName       string
}

type TagCmdArgs struct {
	TagParams
	Alias string
}

func parseEnvPairs(pairs []string) (map[string]string, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(pairs))
	for _, p := range pairs {
		k, v, ok := strings.Cut(p, "=")
		if !ok {
			return nil, fmt.Errorf("invalid --env value %q, expected KEY=value", p)
		}
		out[strings.TrimSpace(k)] = v
	}
	return out, nil
}

func RunAddCmd(args AddCmdArgs) error {
	commandService, err := container.GetCommandService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	env, err := parseEnvPairs(args.Env)
	if err != nil {
		return err
	}

	input := services.CreateCommandConfig{
		Alias:       args.Alias,
		Template:    args.Template,
		ProfileName: stringOrNil(args.Profile),
		Cwd:         stringOrNil(args.Cwd),
		Shell:       stringOrNil(args.Shell),
		Env:         env,
	}
	if args.HasDescription {
		input.Description = &args.Description
	} else {
		settingsService, err := container.GetSettingsService()
		if err != nil {
			return fmt.Errorf("getting settings: %w", err)
		}
		settings := settingsService.Get()
		shouldPrompt := settings.ExecutionSettings.PromptForDescription
		if args.PromptForDescription != nil {
			shouldPrompt = *args.PromptForDescription
		}
		if shouldPrompt {
			prompter, err := container.GetPrompter()
			if err != nil {
				return fmt.Errorf("getting prompter: %w", err)
			}
			description, err := prompter.PromptForDescription()
			if err != nil {
				return fmt.Errorf("prompting for description: %w", err)
			}
			input.Description = &description
		}
	}

	if args.HasTimeout {
		input.Timeout = &args.Timeout
	}
	cmd, err := commandService.CreateCommand(input)
	if err != nil {
		return fmt.Errorf("creating command: %w", err)
	}
	console.Print(presenters.RenderCommandCreated(*cmd, console.Palette()))
	return nil
}

func RunGetCmd(name, profile string) error {
	commandService, err := container.GetCommandService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	cmd, err := commandService.GetCommandWithTags(name, stringOrNil(profile))
	if err != nil {
		return fmt.Errorf("getting command: %w", err)
	}
	console.Print(presenters.RenderCommand(*cmd, console.Palette()))
	return nil
}

func RunUpdateCmd(args UpdateCmdArgs) error {
	commandService, err := container.GetCommandService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	var input services.UpdateCommandConfig
	if args.EditMode || !args.hasFieldFlags() {
		if !isTerminal() {
			return errors.New("nothing to update: pass field flags, or run in a terminal to edit interactively")
		}
		var changed bool
		input, changed, err = editCommandInteractive(commandService, args, console.Palette())
		if errors.Is(err, ui.ErrEditCanceled) {
			console.Muted("Edit canceled, no changes made.")
			return nil
		}
		if err != nil {
			return err
		}
		if !changed {
			console.Muted("No changes made.")
			return nil
		}
	} else {
		input, err = args.toUpdateConfig()
		if err != nil {
			return err
		}
	}

	cmd, err := commandService.UpdateCommand(args.CurrentAlias, stringOrNil(args.Profile), input)
	if err != nil {
		return fmt.Errorf("updating command: %w", err)
	}
	console.Print(presenters.RenderCommandUpdated(*cmd, console.Palette()))
	return nil
}

func RunListCmd(args ListCmdArgs) error {
	commandService, err := container.GetCommandService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}
	var limit *int
	if args.HasLimit {
		limit = &args.Limit
	}

	cmds, err := commandService.ListCommands(args.Order, args.Tags, limit, stringOrNil(args.Profile))
	if err != nil {
		return fmt.Errorf("listing commands: %w", err)
	}

	rendered := presenters.RenderCommandList(cmds, "Commands", args.Fields, console.Palette())
	rowCount := len(cmds)
	return console.PrintPaged(rendered, &rowCount, args.Page)
}

func RunSearchCmd(args SearchCmdArgs) error {
	commandService, err := container.GetCommandService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}
	var limit *int
	if args.HasLimit {
		limit = &args.Limit
	}

	cmds, err := commandService.SearchCommands(args.Term, args.SearchIn, limit, stringOrNil(args.Profile))
	if err != nil {
		return fmt.Errorf("searching commands: %w", err)
	}

	rendered := presenters.RenderCommandList(cmds, "Command search Results", args.Fields, console.Palette())
	rowCount := len(cmds)
	return console.PrintPaged(rendered, &rowCount, args.Page)
}

func RunDeleteCmd(args DeleteCmdArgs) error {
	commandService, err := container.GetCommandService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	profile := stringOrNil(args.Profile)
	cmd, err := commandService.GetCommand(args.Alias, profile)
	if err != nil {
		return fmt.Errorf("getting command: %w", err)
	}
	if err := commandService.DeleteCommand(args.Alias, profile); err != nil {
		return fmt.Errorf("deleting command: %w", err)
	}

	console.Print(presenters.RenderCommandDeleted(*cmd, console.Palette()))
	return nil
}

func RunMoveCmd(args MoveCmdArgs) error {
	commandService, err := container.GetCommandService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	if args.TargetProfileName == "" {
		console.Error("You must specify a target profile")
		return nil
	}

	currentProfileName := stringOrNil(args.ProfileName)

	command, err := commandService.MoveCommand(args.Alias, &args.TargetProfileName, currentProfileName)
	if err != nil {
		return fmt.Errorf("moving command: %w", err)
	}
	console.Print(presenters.RenderCommandMoved(*command, console.Palette()))
	return nil
}

func RunCopyCmd(args CopyCmdArgs) error {
	commandService, err := container.GetCommandService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	if args.TargetProfileName == "" {
		console.Error("You must specify a target profile")
		return nil
	}

	currentProfileName := stringOrNil(args.ProfileName)

	command, err := commandService.CopyCommand(args.Alias, &args.TargetProfileName, stringOrNil(args.NewAlias), currentProfileName)
	if err != nil {
		return fmt.Errorf("copying command: %w", err)
	}
	console.Print(presenters.RenderCommandCopied(*command, console.Palette()))
	return nil
}

func RunTagCmd(args TagCmdArgs) error {
	commandService, err := container.GetCommandService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	result, err := commandService.AddTags(args.Alias, args.TagNames, stringOrNil(args.Profile))
	if err != nil {
		return fmt.Errorf("adding tags: %w", err)
	}
	if len(result.Added) > 0 {
		console.Success(fmt.Sprintf("Added tags to '%s': %s", args.Alias, strings.Join(result.Added, ", ")))
	}
	if len(result.Existing) > 0 {
		console.Muted(fmt.Sprintf("Already tagged with: %s", strings.Join(result.Existing, ", ")))
	}
	return nil
}

func RunUntagCmd(args TagCmdArgs) error {
	commandService, err := container.GetCommandService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	result, err := commandService.RemoveTags(args.Alias, args.TagNames, stringOrNil(args.Profile))
	if err != nil {
		return fmt.Errorf("removing tags: %w", err)
	}
	if len(result.Removed) > 0 {
		console.Success(fmt.Sprintf("Removed tags from '%s': %s", args.Alias, strings.Join(result.Removed, ", ")))
	}
	if len(result.NotAttached) > 0 {
		console.Muted(fmt.Sprintf("Not attached: %s", strings.Join(result.NotAttached, ", ")))
	}
	return nil
}
