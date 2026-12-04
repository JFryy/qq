package cli

import (
	"fmt"
	"io"
	"sort"

	"github.com/JFryy/qq/codec"
	"github.com/spf13/cobra"
)

var completionShells = []string{"bash", "zsh", "fish", "powershell"}

func writeCompletion(cmd *cobra.Command, shell string, w io.Writer) error {
	switch shell {
	case "bash":
		return cmd.GenBashCompletionV2(w, true)
	case "zsh":
		return cmd.GenZshCompletion(w)
	case "fish":
		return cmd.GenFishCompletion(w, true)
	case "powershell":
		return cmd.GenPowerShellCompletionWithDesc(w)
	}
	return fmt.Errorf("unsupported shell %q for --completion (supported: bash, zsh, fish, powershell)", shell)
}

// registerCompletions completes format names for -i and -o, and shells for
// --completion. Positional arguments fall back to file completion.
func registerCompletions(cmd *cobra.Command) {
	formats := func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		exts := codec.GetSupportedExtensions()
		sort.Strings(exts)
		return exts, cobra.ShellCompDirectiveNoFileComp
	}
	_ = cmd.RegisterFlagCompletionFunc("input", formats)
	_ = cmd.RegisterFlagCompletionFunc("output", formats)
	_ = cmd.RegisterFlagCompletionFunc("completion", cobra.FixedCompletions(completionShells, cobra.ShellCompDirectiveNoFileComp))
}
