// vmman4
// Written by J.F. Gratton <jean-francois@famillegratton.net>
// Original timestamp: 2025/09/15 08:35
// Original filename: src/cmd/completion_commands.go
// Bash/Zsh completion scripts via Cobra.

package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var completionCmd = &cobra.Command{
	Use:     "completion",
	Example: "vmman completion bash\nvmman completion zsh",
	Short:   "Generate shell completion scripts",
	Long: `Generate completion scripts for your shell.

Bash:
  $ source <(vmman completion bash)
  # To persist:
  $ vmman completion bash | sudo tee /etc/bash_completion.d/vmman > /dev/null

Zsh:
  $ vmman completion zsh > ~/.zsh[.completion.d]/_vmman
  $ echo 'fpath=($HOME/.zsh $fpath)' >> ~/.zshrc
  $ echo 'autoload -Uz compinit && compinit' >> ~/.zshrc
  # Or, for current session:
  $ source <(vmman completion zsh)
`,
}

var completionBashCmd = &cobra.Command{
	Use:     "bash",
	Example: "source <(vmman completion bash)",
	Short:   "Generate a Bash completion script",
	RunE: func(cmd *cobra.Command, args []string) error {
		// V2 is recommended; writes to stdout
		return rootCmd.GenBashCompletionV2(os.Stdout, true)
	},
}

var completionZshCmd = &cobra.Command{
	Use:     "zsh",
	Example: "source <(vmman completion zsh)",
	Short:   "Generate a Zsh completion script",
	RunE: func(cmd *cobra.Command, args []string) error {
		// Ensure the script is zsh-compatible
		return rootCmd.GenZshCompletion(os.Stdout)
	},
}

func init() {
	rootCmd.AddCommand(completionCmd)
	completionCmd.AddCommand(completionBashCmd, completionZshCmd)
}
