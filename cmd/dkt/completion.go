package dkt

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/brunokazadi/dkt/internal/config"
	"github.com/brunokazadi/dkt/internal/docker"
)

func init() {
	rootCmd.AddCommand(completionCmd())
}

func completionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "completion [bash|zsh|fish|powershell]",
		Short: "Generate shell completion scripts",
		Long: `Generate shell completion scripts for dkt.

To load completions:

  Bash (add to ~/.bashrc):
    source <(dkt completion bash)

  Zsh (add to ~/.zshrc):
    source <(dkt completion zsh)

  Fish:
    dkt completion fish | source

  PowerShell:
    dkt completion powershell | Out-String | Invoke-Expression`,
		DisableFlagsInUseLine: true,
		ValidArgs:             []string{"bash", "zsh", "fish", "powershell"},
		Args:                  cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch args[0] {
			case "bash":
				return rootCmd.GenBashCompletionV2(os.Stdout, true)
			case "zsh":
				return rootCmd.GenZshCompletion(os.Stdout)
			case "fish":
				return rootCmd.GenFishCompletion(os.Stdout, true)
			case "powershell":
				return rootCmd.GenPowerShellCompletionWithDesc(os.Stdout)
			}
			return nil
		},
	}

	return cmd
}

// containerNameCompletion provides dynamic tab-completion for container names.
func containerNameCompletion(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	client, err := config.DockerClient()
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	defer client.Close()

	containers, err := client.ListContainers(cmd.Context(), docker.ListOptions{All: true})
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}

	var suggestions []string
	for _, c := range containers {
		suggestions = append(suggestions, c.Name+"\t"+c.Image+" ("+c.State+")")
		suggestions = append(suggestions, c.ID+"\t"+c.Name+" - "+c.Image)
	}
	return suggestions, cobra.ShellCompDirectiveNoFileComp
}
