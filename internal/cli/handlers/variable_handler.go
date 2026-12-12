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

type AddVarArgs struct {
	Name        string
	Value       string
	HasValue    bool
	Interactive bool
	Profile     string
}

type UpdateVarArgs struct {
	CurrentName string
	NewName     string
	NewValue    string
	HasValue    bool
	EditMode    bool
	Profile     string
	External    bool
}

func (a UpdateVarArgs) hasFieldFlags() bool {
	return a.NewName != "" || a.HasValue
}

func (a UpdateVarArgs) toUpdateConfig() services.UpdateVariableConfig {
	input := services.UpdateVariableConfig{}
	if a.NewName != "" {
		input.NewName = &a.NewName
	}
	if a.HasValue {
		input.Value = &a.NewValue
	}
	return input
}

type ListVarArgs struct {
	ListParams
	Tags []string
}

type DeleteVarArgs struct {
	Name    string
	Profile string
}

type MoveVarArgs struct {
	Name              string
	TargetProfileName string
	ProfileName       string
}

type CopyVarArgs struct {
	Name              string
	TargetProfileName string
	ProfileName       string
	NewName           string
}

type TagVarArgs struct {
	TagParams
	Name string
}

func RunAddVar(args AddVarArgs) error {
	variableService, err := container.GetVariableService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	input := services.CreateVariableConfig{
		Name:        args.Name,
		Value:       args.Value,
		ProfileName: stringOrNil(args.Profile),
	}

	variable, err := variableService.CreateVariable(input)
	if err != nil {
		return fmt.Errorf("creating variable: %w", err)
	}
	console.Print(presenters.RenderVariableCreated(*variable, console.Palette()))
	return nil
}

func RunGetVar(name, profile string) error {
	variableService, err := container.GetVariableService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}
	variable, err := variableService.GetVariableWithTags(name, stringOrNil(profile))
	if err != nil {
		return fmt.Errorf("getting variable: %w", err)
	}
	console.Print(presenters.RenderVariable(*variable, console.Palette()))
	return nil
}

func RunUpdateVar(args UpdateVarArgs) error {
	variableService, err := container.GetVariableService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	var input = services.UpdateVariableConfig{}
	if args.EditMode || !args.hasFieldFlags() {
		if !isTerminal() {
			return fmt.Errorf("nothing to update: pass field flags, or run in a terminal to edit interactively")
		}
		var changed bool
		input, changed, err = editVariableInteractive(variableService, args, console.Palette())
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
		input = args.toUpdateConfig()
	}

	variable, err := variableService.UpdateVariable(args.CurrentName, stringOrNil(args.Profile), input)
	if err != nil {
		return fmt.Errorf("updating variable: %w", err)
	}
	console.Print(presenters.RenderVariableUpdated(*variable, console.Palette()))
	return nil
}

func RunListVar(args ListVarArgs) error {
	variableService, err := container.GetVariableService()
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

	variables, err := variableService.ListVariables(args.Order, args.Tags, limit, stringOrNil(args.Profile))
	if err != nil {
		return fmt.Errorf("listing variables: %w", err)
	}

	rendered := presenters.RenderVariableList(variables, "Variables", args.Fields, console.Palette())
	rowCount := len(variables)
	return console.PrintPaged(rendered, &rowCount, args.Page)
}

func RunSearchVar(args SearchParams) error {
	variableService, err := container.GetVariableService()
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

	variables, err := variableService.SearchVariables(args.Term, args.SearchIn, limit, stringOrNil(args.Profile))
	if err != nil {
		return fmt.Errorf("searching variables: %w", err)
	}

	rendered := presenters.RenderVariableList(variables, "Variable search Results", args.Fields, console.Palette())
	rowCount := len(variables)
	return console.PrintPaged(rendered, &rowCount, args.Page)
}

func RunDeleteVar(args DeleteVarArgs) error {
	variableService, err := container.GetVariableService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	profile := stringOrNil(args.Profile)
	variable, err := variableService.GetVariable(args.Name, profile)
	if err != nil {
		return fmt.Errorf("getting variable: %w", err)
	}
	if err := variableService.DeleteVariable(args.Name, profile); err != nil {
		return fmt.Errorf("deleting variable: %w", err)
	}
	console.Print(presenters.RenderVariableDeleted(*variable, console.Palette()))
	return nil
}

func RunMoveVar(args MoveVarArgs) error {
	variableService, err := container.GetVariableService()
	if err != nil {
		return fmt.Errorf("getting variable service: %w", err)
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

	variable, err := variableService.MoveVariable(args.Name, &args.TargetProfileName, currentProfileName)
	if err != nil {
		return fmt.Errorf("moving variable: %w", err)
	}
	console.Print(presenters.RenderVariableMoved(*variable, console.Palette()))
	return nil
}

func RunCopyVar(args CopyVarArgs) error {
	variableService, err := container.GetVariableService()
	if err != nil {
		return fmt.Errorf("getting variable service: %w", err)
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

	variable, err := variableService.CopyVariable(args.Name, &args.TargetProfileName, stringOrNil(args.NewName), currentProfileName)
	if err != nil {
		return fmt.Errorf("copying variable: %w", err)
	}
	console.Print(presenters.RenderVariableCopied(*variable, console.Palette()))
	return nil
}

func RunTagVar(args TagVarArgs) error {
	variableService, err := container.GetVariableService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	result, err := variableService.AddTags(args.Name, args.TagNames, stringOrNil(args.Profile))
	if err != nil {
		return fmt.Errorf("adding tags: %w", err)
	}
	if len(result.Added) > 0 {
		console.Success(fmt.Sprintf("Added tags to '%s': %s", args.Name, strings.Join(result.Added, ", ")))
	}
	if (len(result.Existing)) > 0 {
		console.Warning(fmt.Sprintf("Already tagged with: %s", strings.Join(result.Existing, ", ")))
	}
	return nil
}

func RunUntagVar(args TagVarArgs) error {
	variableService, err := container.GetVariableService()
	if err != nil {
		return fmt.Errorf("getting command service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}
	result, err := variableService.RemoveTags(args.Name, args.TagNames, stringOrNil(args.Profile))
	if err != nil {
		return fmt.Errorf("removing tags: %w", err)
	}
	if len(result.Removed) > 0 {
		console.Success(fmt.Sprintf("Removed tags from '%s': %s", args.Name, strings.Join(result.Removed, ", ")))
	}
	if len(result.NotAttached) > 0 {
		console.Muted(fmt.Sprintf("Not attached: %s", strings.Join(result.NotAttached, ", ")))
	}
	return nil
}
