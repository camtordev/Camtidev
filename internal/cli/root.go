package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// newRoot builds the command tree with every text in lang.
func (a *App) newRoot(lang string) *cobra.Command {
	root := &cobra.Command{
		Use:               "bunji",
		Short:             a.tr.T(lang, keyRootShort),
		Long:              a.tr.T(lang, keyRootLong),
		Args:              cobra.ArbitraryArgs,
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		// Cobra's own default, which it only applies on its built-in unknown-command path.
		SuggestionsMinimumDistance: 2,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return unknownCommand(cmd, args[0])
			}
			return cmd.Help()
		},
	}
	root.SetOut(a.deps.Out)
	root.SetErr(a.deps.Err)
	root.PersistentFlags().String(langFlag, "",
		a.tr.T(lang, keyFlagLang, strings.Join(a.tr.Languages(), ", ")))
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return usageError(keyErrorUsage, err, err.Error())
	})
	// Commands without behavior yet.
	for _, name := range []string{"init"} {
		root.AddCommand(a.stubCommand(lang, name))
	}
	root.AddCommand(a.generateCommand(lang), a.statusCommand(lang), a.costCommand(lang), a.adaptersCommand(lang),
		a.reviewCommand(lang), a.packageCommand(lang), a.deployCommand(lang),
		a.askCommand(lang), a.serveCommand(lang))
	a.localizeHelp(root, lang)
	return root
}

// stubCommand returns a command that answers ErrNotImplemented.
func (a *App) stubCommand(lang, name string) *cobra.Command {
	return &cobra.Command{
		Use:   name,
		Short: a.tr.T(lang, keyCmdPrefix+name+keyShortSuffix),
		Args:  cobra.ArbitraryArgs,
		RunE: func(*cobra.Command, []string) error {
			return &UserError{
				Key:  keyNotImplemented,
				Args: []any{name},
				Err:  fmt.Errorf("%w: %s", ErrNotImplemented, name),
			}
		},
	}
}

// noArgs rejects positional arguments as a usage error.
func noArgs(_ *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	joined := strings.Join(args, " ")
	return usageError(keyUnexpectedArgs, fmt.Errorf("unexpected arguments: %s", joined), joined)
}

// unknownCommand reports name as an unknown command, with suggestions when cobra has some.
func unknownCommand(root *cobra.Command, name string) error {
	cause := fmt.Errorf("unknown command %q", name)
	if suggestions := root.SuggestionsFor(name); len(suggestions) > 0 {
		return usageError(keyUnknownSuggest, cause, name, strings.Join(suggestions, ", "))
	}
	return usageError(keyUnknownCommand, cause, name)
}

// resolveLang returns the language given by --lang, or the default one. An unavailable language is
// a usage error.
func (a *App) resolveLang(args []string) (string, error) {
	lang := langFromArgs(args)
	if lang == "" {
		lang = a.deps.Lang
	}
	if a.tr.Has(lang) {
		return lang, nil
	}
	available := strings.Join(a.tr.Languages(), ", ")
	return a.deps.Lang, usageError(keyUnknownLanguage, fmt.Errorf("unknown language %q", lang), lang, available)
}

// langFromArgs returns the last value of --lang before "--", or "" when it is absent. It runs
// before Cobra so the command tree is built in the right language.
func langFromArgs(args []string) string {
	lang := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == endOfFlags {
			break
		}
		if value, ok := strings.CutPrefix(arg, endOfFlags+langFlag+"="); ok {
			lang = value
		} else if arg == endOfFlags+langFlag && i+1 < len(args) {
			lang = args[i+1]
			i++
		}
	}
	return lang
}
