package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newCompletionCommand(rootCmd *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "completion [bash|zsh|fish|powershell]",
		Short: "Generate shell completion scripts",
		Long: `Generate shell completion scripts for barknode.

Supported shells: bash, zsh, fish, powershell`,
		Args:      cobra.ExactArgs(1),
		ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			switch args[0] {
			case "bash":
				fmt.Fprintln(out, "# Add to ~/.bashrc or source directly:")
				fmt.Fprintln(out, "#   source <(barknode completion bash)")
				fmt.Fprintln(out, "# Or for persistent installation:")
				fmt.Fprintln(out, "#   barknode completion bash > /etc/bash_completion.d/barknode")
				return rootCmd.GenBashCompletionV2(out, true)
			case "zsh":
				fmt.Fprintln(out, "# Add to ~/.zshrc:")
				fmt.Fprintln(out, "#   source <(barknode completion zsh)")
				fmt.Fprintln(out, "# Or for persistent installation:")
				fmt.Fprintln(out, `#   barknode completion zsh > "${fpath[1]}/_barknode"`)
				fmt.Fprintln(out, "#   compinit")
				return rootCmd.GenZshCompletion(out)
			case "fish":
				fmt.Fprintln(out, "# Add to fish config:")
				fmt.Fprintln(out, "#   barknode completion fish | source")
				return rootCmd.GenFishCompletion(out, true)
			case "powershell":
				return rootCmd.GenPowerShellCompletionWithDesc(out)
			default:
				return fmt.Errorf("unsupported shell %q; supported: bash, zsh, fish, powershell", args[0])
			}
		},
	}
}
