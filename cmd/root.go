package cmd

import (
	"github.com/spf13/cobra"
)

var version = "dev"

var configFile string

var appConfig Config
var allowStdinPassphrase bool

func NewRootCommand() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:     "barknode",
		Short:   "Barknode command line interface",
		Version: version,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := LoadConfig(configFile)
			if err != nil {
				return err
			}
			appConfig = cfg
			return nil
		},
	}

	rootCmd.PersistentFlags().StringVar(&configFile, "config", "", "Path to CLI config file")
	rootCmd.PersistentFlags().BoolVar(&quietMode, "quiet", false, "Suppress informational output")
	rootCmd.PersistentFlags().BoolVar(&allowStdinPassphrase, "allow-stdin-passphrase", false, "Allow reading passphrase from stdin in non-interactive mode")
	rootCmd.AddCommand(newVersionCommand())
	rootCmd.AddCommand(newLoginCommand())
	rootCmd.AddCommand(newWorkspaceCommand())
	rootCmd.AddCommand(newCheckCommand())
	rootCmd.AddCommand(newCompletionCommand(rootCmd))
	rootCmd.AddCommand(newConfigCommand())
	rootCmd.AddCommand(newLogoutCommand())
	rootCmd.AddCommand(newMachineClientCommand())
	rootCmd.AddCommand(newIntegrationCommand())
	rootCmd.AddCommand(newAccountIntegrationCommand())
	rootCmd.AddCommand(newStatusPageCommand())
	rootCmd.AddCommand(newMaintenanceWindowCommand())
	rootCmd.AddCommand(newSSOCommand())

	return rootCmd
}

// Execute runs the root command.
func Execute() error {
	rootCmd := NewRootCommand()
	return rootCmd.Execute()
}
