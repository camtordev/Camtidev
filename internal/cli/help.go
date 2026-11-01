package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

// localizeHelp translates the help command, the help flags and the usage text of the tree.
func (a *App) localizeHelp(root *cobra.Command, lang string) {
	root.InitDefaultHelpCmd()
	for _, cmd := range root.Commands() {
		if cmd.Name() == helpName {
			cmd.Short = a.tr.T(lang, keyHelpShort)
			cmd.Long = cmd.Short
		}
	}
	a.localizeHelpFlags(root, lang)
	root.SetUsageFunc(func(cmd *cobra.Command) error {
		return a.writeUsage(cmd.OutOrStderr(), cmd, lang)
	})
}

// localizeHelpFlags translates the --help flag of cmd and its descendants.
func (a *App) localizeHelpFlags(cmd *cobra.Command, lang string) {
	cmd.DisableFlagsInUseLine = true
	cmd.InitDefaultHelpFlag()
	cmd.Flags().Lookup(helpName).Usage = a.tr.T(lang, keyFlagHelp)
	for _, child := range cmd.Commands() {
		a.localizeHelpFlags(child, lang)
	}
}

// writeUsage writes the translated usage of cmd.
func (a *App) writeUsage(w io.Writer, cmd *cobra.Command, lang string) error {
	var b strings.Builder
	b.WriteString(a.tr.T(lang, keyHelpUsage))
	// The root runs only to show help or reject unknown commands, so it shows no bare use line.
	if cmd.Runnable() && !cmd.HasAvailableSubCommands() {
		b.WriteString("\n  " + cmd.UseLine())
	}
	if cmd.HasAvailableSubCommands() {
		fmt.Fprintf(&b, "\n  %s [%s]", cmd.CommandPath(), a.tr.T(lang, keyHelpCommandArg))
		b.WriteString("\n\n" + a.tr.T(lang, keyHelpCommands))
		for _, sub := range cmd.Commands() {
			if sub.IsAvailableCommand() || sub.Name() == helpName {
				fmt.Fprintf(&b, "\n  %-*s %s", sub.NamePadding(), sub.Name(), sub.Short)
			}
		}
	}
	if cmd.HasAvailableLocalFlags() {
		b.WriteString("\n\n" + a.tr.T(lang, keyHelpFlags) + "\n")
		b.WriteString(strings.TrimRight(cmd.LocalFlags().FlagUsages(), " \n"))
	}
	if cmd.HasAvailableInheritedFlags() {
		b.WriteString("\n\n" + a.tr.T(lang, keyHelpGlobalFlags) + "\n")
		b.WriteString(strings.TrimRight(cmd.InheritedFlags().FlagUsages(), " \n"))
	}
	if cmd.HasAvailableSubCommands() {
		b.WriteString("\n\n" + a.tr.T(lang, keyHelpMore, cmd.CommandPath()))
	}
	b.WriteString("\n")
	_, err := io.WriteString(w, b.String())
	if err != nil {
		return fmt.Errorf("cli: write usage: %w", err)
	}
	return nil
}
