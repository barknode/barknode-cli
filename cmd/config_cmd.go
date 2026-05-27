package cmd

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newConfigCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage CLI configuration",
	}

	cmd.AddCommand(newConfigShowCommand())
	cmd.AddCommand(newConfigGetCommand())
	setCmd := newConfigSetCommand()
	setCmd.ValidArgsFunction = func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return []string{"api_url", "keycloak_url", "realm", "workspace_id", "client_id", "ca_file", "insecure_skip_verify"}, cobra.ShellCompDirectiveNoFileComp
		}
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	cmd.AddCommand(setCmd)

	return cmd
}

func newConfigShowCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show effective configuration",
		RunE: func(cmd *cobra.Command, _ []string) error {
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintf(w, "api_url:\t%s\n", displayOrNotSet(appConfig.APIURL))
			fmt.Fprintf(w, "keycloak_url:\t%s\n", displayOrNotSet(appConfig.KeycloakURL))
			fmt.Fprintf(w, "realm:\t%s\n", displayOrNotSet(appConfig.Realm))
			fmt.Fprintf(w, "workspace_id:\t%s\n", displayOrNotSet(appConfig.DefaultWorkspaceID))
			fmt.Fprintf(w, "client_id:\t%s\n", displayOrNotSet(appConfig.ClientID))
			fmt.Fprintf(w, "ca_file:\t%s\n", displayOrNotSet(appConfig.CAFile))
			fmt.Fprintf(w, "insecure_skip_verify:\t%t\n", appConfig.InsecureSkipVerify)
			if appConfig.ClientID != "" {
				fmt.Fprintln(w, "client_secret:\t[stored in credentials.enc]")
			} else {
				fmt.Fprintln(w, "client_secret:\t(not set)")
			}
			return w.Flush()
		},
	}
}

func newConfigGetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "get <key>",
		Short: "Get a single config value",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			val, ok := configValueByKey(args[0], appConfig)
			if !ok {
				return fmt.Errorf("unsupported config key %q", args[0])
			}
			fmt.Fprintln(cmd.OutOrStdout(), val)
			return nil
		},
	}
}

func newConfigSetCommand() *cobra.Command {
	var keyFlag string
	cmd := &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a config value",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := args[0]
			value := args[1]

			if key == "client_secret" {
				return fmt.Errorf("use 'barknode login --client-id' to manage machine client credentials")
			}

			cfg := appConfig
			switch key {
			case "api_url":
				cfg.APIURL = value
			case "keycloak_url":
				cfg.KeycloakURL = value
			case "realm":
				cfg.Realm = value
			case "workspace_id":
				cfg.DefaultWorkspaceID = value
			case "client_id":
				cfg.ClientID = value
			case "ca_file":
				cfg.CAFile = value
			case "insecure_skip_verify":
				norm := strings.ToLower(strings.TrimSpace(value))
				if norm == "true" || norm == "1" || norm == "yes" {
					cfg.InsecureSkipVerify = true
				} else if norm == "false" || norm == "0" || norm == "no" {
					cfg.InsecureSkipVerify = false
				} else {
					return fmt.Errorf("insecure_skip_verify must be true or false")
				}
			default:
				return fmt.Errorf("unsupported config key %q", key)
			}

			if err := SaveConfig(cfg, configFile); err != nil {
				return err
			}
			appConfig = cfg
			return nil
		},
	}
	cmd.Flags().StringVar(&keyFlag, "key", "", "Config key")
	_ = cmd.Flags().MarkHidden("key")
	_ = cmd.RegisterFlagCompletionFunc("key", func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return []string{"api_url", "keycloak_url", "realm", "workspace_id", "client_id", "ca_file", "insecure_skip_verify"}, cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

func configValueByKey(key string, cfg Config) (string, bool) {
	switch strings.TrimSpace(key) {
	case "api_url":
		return cfg.APIURL, true
	case "keycloak_url":
		return cfg.KeycloakURL, true
	case "realm":
		return cfg.Realm, true
	case "workspace_id":
		return cfg.DefaultWorkspaceID, true
	case "client_id":
		return cfg.ClientID, true
	case "ca_file":
		return cfg.CAFile, true
	case "insecure_skip_verify":
		if cfg.InsecureSkipVerify {
			return "true", true
		}
		return "false", true
	default:
		return "", false
	}
}

func displayOrNotSet(v string) string {
	if strings.TrimSpace(v) == "" {
		return "(not set)"
	}
	return v
}
