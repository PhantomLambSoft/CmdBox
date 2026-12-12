package commands

import (
	"github.com/PhantomLambSoft/CmdBox/internal/cli/handlers"
	"github.com/spf13/cobra"
)

var cmdCmd = &cobra.Command{
	Use:     "cmd",
	Aliases: []string{"cmds"},
	Short:   "Manage saved commands",
}

var cmdAddCmd = &cobra.Command{
	Use:   "add [alias] [template] [description]",
	Short: "Add a new command",
	Args:  cobra.RangeArgs(0, 3),
	RunE:  runCmdAdd,
}

var cmdGetCmd = &cobra.Command{
	Use:   "get <alias>",
	Short: "Get a command",
	Args:  cobra.ExactArgs(1),
	RunE:  runCmdGet,
}

var cmdUpdateCmd = &cobra.Command{
	Use:     "update <alias>",
	Aliases: []string{"edit"},
	Short:   "Update an existing command",
	Args:    cobra.ExactArgs(1),
	RunE:    runCmdUpdate,
}

var cmdListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List commands",
	RunE:    runCmdList,
}

var cmdSearchCmd = &cobra.Command{
	Use:     "search <term>",
	Aliases: []string{"find"},
	Short:   "Search for commands",
	Args:    cobra.ExactArgs(1),
	RunE:    runCmdSearch,
}

var cmdDeleteCmd = &cobra.Command{
	Use:     "delete <alias>",
	Aliases: []string{"rm", "del", "remove"},
	Short:   "Delete a command",
	Args:    cobra.ExactArgs(1),
	RunE:    runCmdDelete,
}

var cmdMoveCmd = &cobra.Command{
	Use:   "move <alias>",
	Short: "Move a command to another profile",
	Args:  cobra.RangeArgs(1, 3),
	RunE:  runCmdMove,
}

var cmdCopyCmd = &cobra.Command{
	Use:   "copy <alias>",
	Short: "Copy a command to another profile",
	Args:  cobra.RangeArgs(1, 3),
	RunE:  runCmdCopy,
}

var cmdTagCmd = &cobra.Command{
	Use:   "tag <alias> <tag>...",
	Short: "Tag a command with one or more tags",
	Args:  cobra.MinimumNArgs(2),
	RunE:  runCmdAttachTags,
}

var cmdUntagCmd = &cobra.Command{
	Use:   "untag <alias> <tag>...",
	Short: "Untag a command",
	Args:  cobra.MinimumNArgs(2),
	RunE:  runCmdDetachTags,
}

// Package-level indirections over the handlers package calls used by this file's RunE
// functions, so tests can substitute mocks instead of exercising real handlers (and the
// real container/database they reach into).
var (
	callRunAddCmd    = handlers.RunAddCmd
	callRunGetCmd    = handlers.RunGetCmd
	callRunUpdateCmd = handlers.RunUpdateCmd
	callRunListCmd   = handlers.RunListCmd
	callRunSearchCmd = handlers.RunSearchCmd
	callRunDeleteCmd = handlers.RunDeleteCmd
	callRunMoveCmd   = handlers.RunMoveCmd
	callRunCopyCmd   = handlers.RunCopyCmd
	callRunTagCmd    = handlers.RunTagCmd
	callRunUntagCmd  = handlers.RunUntagCmd
)

func init() {
	cmdAddCmd.Flags().StringP("description", "d", "", "Description of the command")
	cmdAddCmd.Flags().BoolP("interactive", "i", false, "Prompt for every field")
	cmdAddCmd.Flags().String("cwd", "", "Working directory to store on the command")
	cmdAddCmd.Flags().String("shell", "", "Shell to store on the command")
	cmdAddCmd.Flags().StringArray("env", nil, "Environment variable KEY=VALUE (repeatable)")
	cmdAddCmd.Flags().Int("timeout", 0, "Timeout in seconds")
	cmdAddCmd.Flags().StringP("profile", "p", "", "Profile to add this command to")
	cmdAddCmd.Flags().Bool("no-prompt", false, "Do not prompt for description")
	cmdAddCmd.Flags().Bool("prompt", false, "Prompt for description")

	cmdAddCmd.MarkFlagsMutuallyExclusive("no-prompt", "prompt")

	cmdGetCmd.Flags().StringP("profile", "p", "", "Profile to look in")

	cmdUpdateCmd.Flags().StringP("template", "t", "", "New template")
	cmdUpdateCmd.Flags().StringP("description", "d", "", "New description")
	cmdUpdateCmd.Flags().String("alias", "", "New alias (rename)")
	cmdUpdateCmd.Flags().String("cwd", "", "New working directory")
	cmdUpdateCmd.Flags().Bool("clear-cwd", false, "Clear the stored working directory")
	cmdUpdateCmd.Flags().String("shell", "", "New shell")
	cmdUpdateCmd.Flags().Bool("clear-shell", false, "Clear the stored shell")
	cmdUpdateCmd.Flags().StringArray("env", nil, "New environment variables (replaces stored)")
	cmdUpdateCmd.Flags().Bool("clear-env", false, "Clear stored environment variables")
	cmdUpdateCmd.Flags().Int("timeout", 0, "New timeout")
	cmdUpdateCmd.Flags().Bool("clear-timeout", false, "Clear the stored timeout")
	cmdUpdateCmd.Flags().BoolP("edit", "", false, "Interactively edit current fields")
	cmdUpdateCmd.Flags().BoolP("external", "e", false, "Edit command in default text editor")
	cmdUpdateCmd.Flags().StringP("profile", "p", "", "Profile to look in")

	cmdUpdateCmd.MarkFlagsMutuallyExclusive("cwd", "clear-cwd")
	cmdUpdateCmd.MarkFlagsMutuallyExclusive("shell", "clear-shell")
	cmdUpdateCmd.MarkFlagsMutuallyExclusive("env", "clear-env")
	cmdUpdateCmd.MarkFlagsMutuallyExclusive("timeout", "clear-timeout")

	cmdListCmd.Flags().StringSlice("tag", nil, "Filter by tag (repeatable)")
	cmdListCmd.Flags().String("order", "", "Field to order by")
	cmdListCmd.Flags().StringSlice("field", nil, "Fields to display (repeatable)")
	cmdListCmd.Flags().Int("limit", 0, "Max results")
	cmdListCmd.Flags().Bool("page", false, "Force paging on")
	cmdListCmd.Flags().Bool("no-page", false, "Force paging off")
	cmdListCmd.Flags().StringP("profile", "p", "", "Profile to list from")
	cmdListCmd.MarkFlagsMutuallyExclusive("page", "no-page")

	cmdSearchCmd.Flags().StringSlice("in", nil, "Fields to search in (repeatable)")
	cmdSearchCmd.Flags().StringSlice("field", nil, "Fields to display (repeatable)")
	cmdSearchCmd.Flags().Int("limit", 0, "Max results")
	cmdSearchCmd.Flags().Bool("page", false, "Force paging on")
	cmdSearchCmd.Flags().Bool("no-page", false, "Force paging off")
	cmdSearchCmd.Flags().StringP("profile", "p", "", "Profile to search in")
	cmdSearchCmd.MarkFlagsMutuallyExclusive("page", "no-page")

	cmdDeleteCmd.Flags().StringP("profile", "p", "", "Profile to delete from")

	cmdMoveCmd.Flags().StringP("target", "t", "", "Target to move to")
	cmdMoveCmd.Flags().StringP("from", "f", "", "Profile to move from (defaults to current)")

	cmdCopyCmd.Flags().StringP("target", "t", "", "Target to copy to")
	cmdCopyCmd.Flags().StringP("from", "f", "", "Profile to copy from (defaults to current)")
	cmdCopyCmd.Flags().StringP("new-alias", "n", "", "New alias")

	cmdTagCmd.Flags().StringP("profile", "p", "", "Profile to look in")
	cmdUntagCmd.Flags().StringP("profile", "p", "", "Profile to look in")

	cmdCmd.AddCommand(
		cmdAddCmd,
		cmdGetCmd,
		cmdUpdateCmd,
		cmdListCmd,
		cmdSearchCmd,
		cmdDeleteCmd,
		cmdMoveCmd,
		cmdCopyCmd,
		cmdTagCmd,
		cmdUntagCmd,
	)
	rootCmd.AddCommand(cmdCmd)
}

func runCmdAdd(cmd *cobra.Command, args []string) error {
	profile := getProfile(cmd)
	interactive := getInteractiveFlag(cmd)
	cwd := getStringFlag(cmd, "cwd")
	shell := getStringFlag(cmd, "shell")
	env, _ := cmd.Flags().GetStringArray("env")

	raw := handlers.AddCmdArgs{
		Interactive: interactive,
		Cwd:         cwd,
		Shell:       shell,
		Env:         env,
		Profile:     profile,
	}
	if len(args) > 0 {
		raw.Alias = args[0]
	}
	if len(args) > 1 {
		raw.Template = args[1]
		raw.HasTemplate = true
	}
	if len(args) > 2 {
		raw.Description = args[2]
		raw.HasDescription = true
	}
	if !raw.HasDescription {
		description := getDescriptionFlag(cmd)
		if description != "" {
			raw.Description = description
			raw.HasDescription = true
		}
	}

	if cmd.Flags().Changed("no-prompt") {
		noPrompt := getBoolFlag(cmd, "no-prompt")
		shouldPrompt := !noPrompt
		raw.PromptForDescription = &shouldPrompt
	} else if cmd.Flags().Changed("prompt") {
		shouldPrompt := getBoolFlag(cmd, "prompt")
		raw.PromptForDescription = &shouldPrompt
	}

	if cmd.Flags().Changed("timeout") {
		raw.Timeout, _ = cmd.Flags().GetInt("timeout")
	}
	return callRunAddCmd(raw)
}

func runCmdGet(cmd *cobra.Command, args []string) error {
	profile := getProfile(cmd)
	return callRunGetCmd(args[0], profile)
}

func runCmdUpdate(cmd *cobra.Command, args []string) error {
	editMode := getEditMode(cmd)

	raw := handlers.UpdateCmdArgs{
		CurrentAlias: args[0],
		EditMode:     editMode,
		Profile:      getProfile(cmd),
		External:     getBoolFlag(cmd, "external"),
	}

	if cmd.Flags().Changed("template") {
		raw.Template = getStringFlag(cmd, "template")
		raw.HasTemplate = true
	}
	if cmd.Flags().Changed("description") {
		raw.Description = getStringFlag(cmd, "description")
		raw.HasDescription = true
	}
	if cmd.Flags().Changed("alias") {
		raw.NewAlias = getStringFlag(cmd, "alias")
	}
	if cmd.Flags().Changed("cwd") {
		raw.Cwd = getStringFlag(cmd, "cwd")
		raw.HasCwd = true
	}
	raw.ClearCwd = getBoolFlag(cmd, "clear-cwd")
	if cmd.Flags().Changed("shell") {
		raw.Shell = getStringFlag(cmd, "shell")
		raw.HasShell = true
	}
	raw.ClearShell = getBoolFlag(cmd, "clear-shell")
	if cmd.Flags().Changed("env") {
		raw.Env, _ = cmd.Flags().GetStringArray("env")
		raw.HasEnv = true
	}
	raw.ClearEnv = getBoolFlag(cmd, "clear-env")
	if cmd.Flags().Changed("timeout") {
		raw.Timeout, _ = cmd.Flags().GetInt("timeout")
		raw.HasTimeout = true
	}
	raw.ClearTimeout = getBoolFlag(cmd, "clear-timeout")

	return callRunUpdateCmd(raw)
}

func runCmdList(cmd *cobra.Command, args []string) error {
	page, err := getPage(cmd)
	if err != nil {
		return err
	}
	raw := handlers.ListCmdArgs{
		Order:   getOrder(cmd),
		Fields:  getFields(cmd),
		Page:    page,
		Profile: getProfile(cmd),
		Tags:    getTags(cmd),
	}
	if cmd.Flags().Changed("limit") {
		raw.Limit = getLimit(cmd)
		raw.HasLimit = true
	}
	return callRunListCmd(raw)
}

func runCmdSearch(cmd *cobra.Command, args []string) error {
	page, err := getPage(cmd)
	if err != nil {
		return err
	}
	searchIn, _ := cmd.Flags().GetStringSlice("in")
	raw := handlers.SearchCmdArgs{
		Term:     args[0],
		SearchIn: searchIn,
		Fields:   getFields(cmd),
		Page:     page,
		Profile:  getProfile(cmd),
	}
	if cmd.Flags().Changed("limit") {
		raw.Limit = getLimit(cmd)
		raw.HasLimit = true
	}
	return callRunSearchCmd(raw)
}

func runCmdDelete(cmd *cobra.Command, args []string) error {
	return callRunDeleteCmd(handlers.DeleteCmdArgs{
		Alias:   args[0],
		Profile: getProfile(cmd),
	})
}

func runCmdMove(cmd *cobra.Command, args []string) error {
	var err error
	var targetProfile string
	if len(args) > 1 {
		targetProfile = args[1]
	}

	if targetProfile == "" {
		targetProfile, err = cmd.Flags().GetString("target")
		if err != nil {
			return err
		}
	}

	var profileName string
	if len(args) > 2 {
		profileName = args[2]
	}
	if profileName == "" {
		profileName, err = cmd.Flags().GetString("from")
		if err != nil {
			return err
		}
	}

	raw := handlers.MoveCmdArgs{
		Alias:             args[0],
		TargetProfileName: targetProfile,
		ProfileName:       profileName,
	}

	return callRunMoveCmd(raw)
}

func runCmdCopy(cmd *cobra.Command, args []string) error {
	var err error
	var targetProfile string
	if len(args) > 1 {
		targetProfile = args[1]
	}

	if targetProfile == "" {
		targetProfile, err = cmd.Flags().GetString("target")
		if err != nil {
			return err
		}
	}

	var profileName string
	if len(args) > 2 {
		profileName = args[2]
	}
	if profileName == "" {
		profileName, err = cmd.Flags().GetString("from")
		if err != nil {
			return err
		}
	}

	newAlias, err := cmd.Flags().GetString("new-alias")
	if err != nil {
		return err
	}

	raw := handlers.CopyCmdArgs{
		Alias:             args[0],
		NewAlias:          newAlias,
		ProfileName:       profileName,
		TargetProfileName: targetProfile,
	}

	return callRunCopyCmd(raw)
}

func runCmdAttachTags(cmd *cobra.Command, args []string) error {
	return callRunTagCmd(handlers.TagCmdArgs{
		Alias:    args[0],
		TagNames: args[1:],
		Profile:  getProfile(cmd),
	})
}

func runCmdDetachTags(cmd *cobra.Command, args []string) error {
	return callRunUntagCmd(handlers.TagCmdArgs{
		Alias:    args[0],
		TagNames: args[1:],
		Profile:  getProfile(cmd),
	})
}
