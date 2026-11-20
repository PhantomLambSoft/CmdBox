package handlers

import (
	"errors"
	"fmt"

	"github.com/PhantomLambSoft/CmdBox/internal/cli/ui"
	"github.com/PhantomLambSoft/CmdBox/internal/cli/ui/presenters"
	"github.com/PhantomLambSoft/CmdBox/internal/container"
	"github.com/PhantomLambSoft/CmdBox/internal/services"
)

type AddTagArgs struct {
	Name                 string
	Description          string
	HasDescription       bool
	PromptForDescription *bool
	Interactive          bool
}

type UpdateTagArgs struct {
	CurrentName    string
	NewName        string
	Description    string
	HasDescription bool
	SetPairs       string
	EditMode       bool
	EditFields     string
	External       bool
}

func (a UpdateTagArgs) hasFieldFlags() bool {
	return a.NewName != "" || a.HasDescription
}

func (a UpdateTagArgs) toUpdateConfig() (services.UpdateTagConfig, error) {
	input := services.UpdateTagConfig{}
	if a.NewName != "" {
		input.NewName = &a.NewName
	}
	if a.HasDescription {
		input.Description = &a.Description
	}
	return input, nil
}

type ListTagArgs struct {
	ListParams
}

type SearchTagArgs struct {
	SearchParams
}

type DeleteTagArgs struct {
	Name string
}

func RunAddTag(args AddTagArgs) error {
	tagService, err := container.GetTagService()
	if err != nil {
		return fmt.Errorf("getting tag service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	var description *string
	if args.HasDescription {
		description = &args.Description
	} else {
		settingsService, err := container.GetSettingsService()
		if err != nil {
			return fmt.Errorf("getting settings service: %w", err)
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
			promptedDescription, err := prompter.PromptForDescription()
			if err != nil {
				return fmt.Errorf("prompting for description: %w", err)
			}
			description = &promptedDescription
		}
	}

	tag, err := tagService.CreateTag(args.Name, description)
	if err != nil {
		return fmt.Errorf("creating tag: %w", err)
	}

	console.Print(presenters.RenderTagCreated(*tag, console.Palette()))
	return nil
}

func RunGetTag(name string) error {
	tagService, err := container.GetTagService()
	if err != nil {
		return fmt.Errorf("getting tag service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	tag, err := tagService.GetTag(name)
	if err != nil {
		return fmt.Errorf("getting tag: %w", err)
	}

	console.Print(presenters.RenderTag(*tag, console.Palette()))
	return nil
}

func RunUpdateTag(args UpdateTagArgs) error {
	tagService, err := container.GetTagService()
	if err != nil {
		return fmt.Errorf("getting tag service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	input := services.UpdateTagConfig{}
	if args.EditMode || !args.hasFieldFlags() {
		if !isTerminal() {
			return errors.New("nothing to update: pass field flags, or run in a terminal to edit interactively")
		}
		var changed bool
		input, changed, err = editTagInteractive(tagService, args, console.Palette())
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

	tag, err := tagService.UpdateTag(args.CurrentName, input)
	if err != nil {
		return fmt.Errorf("updating tag: %w", err)
	}

	console.Print(presenters.RenderTagUpdated(*tag, console.Palette()))
	return nil
}

func RunListTag(args ListTagArgs) error {
	tagService, err := container.GetTagService()
	if err != nil {
		return fmt.Errorf("getting tag service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	var limit *int
	if args.HasLimit {
		limit = &args.Limit
	}

	tags, err := tagService.ListTags(args.Order, limit)
	if err != nil {
		return fmt.Errorf("listing tags: %w", err)
	}

	rendered := presenters.RenderTagList(tags, "Tags", args.Fields, console.Palette())
	rowCount := len(tags)
	return console.PrintPaged(rendered, &rowCount, args.Page)
}

func RunSearchTag(args SearchTagArgs) error {
	tagService, err := container.GetTagService()
	if err != nil {
		return fmt.Errorf("getting tag service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}
	var limit *int
	if args.HasLimit {
		limit = &args.Limit
	}

	tags, err := tagService.Search(args.Term, args.SearchIn, limit)
	if err != nil {
		return fmt.Errorf("searching tags: %w", err)
	}

	rendered := presenters.RenderTagList(tags, "Tag search results", args.Fields, console.Palette())
	rowCount := len(tags)
	return console.PrintPaged(rendered, &rowCount, args.Page)
}

func RunDeleteTag(args DeleteTagArgs) error {
	tagService, err := container.GetTagService()
	if err != nil {
		return fmt.Errorf("getting tag service: %w", err)
	}
	console, err := container.GetConsole()
	if err != nil {
		return fmt.Errorf("getting console: %w", err)
	}

	tag, err := tagService.GetTag(args.Name)
	if err != nil {
		return fmt.Errorf("getting tag: %w", err)
	}
	if err := tagService.DeleteTag(args.Name); err != nil {
		return fmt.Errorf("deleting tag: %w", err)
	}
	console.Print(presenters.RenderTagDeleted(*tag, console.Palette()))
	return nil
}
