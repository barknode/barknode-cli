package cmd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

func newIntegrationCommand() *cobra.Command {
	var workspaceFlag string
	cmd := &cobra.Command{Use: "integration", Short: "Manage workspace integrations"}
	cmd.PersistentFlags().StringVar(&workspaceFlag, "workspace", "", "Workspace ID")
	cmd.PersistentFlags().StringVar(&outputFormat, "output", "table", "Output format: table|json")
	_ = cmd.RegisterFlagCompletionFunc("output", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return []string{"table", "json"}, cobra.ShellCompDirectiveNoFileComp
	})

	cmd.AddCommand(newIntegrationListCommand(&workspaceFlag))
	cmd.AddCommand(newIntegrationGetCommand(&workspaceFlag))
	cmd.AddCommand(newIntegrationCreateCommand(&workspaceFlag))
	cmd.AddCommand(newIntegrationUpdateCommand(&workspaceFlag))
	cmd.AddCommand(newIntegrationEnableCommand(&workspaceFlag, true))
	cmd.AddCommand(newIntegrationEnableCommand(&workspaceFlag, false))
	cmd.AddCommand(newIntegrationDeleteCommand(&workspaceFlag))
	cmd.AddCommand(newIntegrationTestCommand(&workspaceFlag))
	return cmd
}

func newIntegrationListCommand(workspaceFlag *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List integrations",
		RunE: func(cmd *cobra.Command, _ []string) error {
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsid))
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var rows []struct {
				ID           string `json:"id"`
				ProviderType string `json:"provider_type"`
				Enabled      bool   `json:"enabled"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
				return err
			}
			table := make([][]string, 0, len(rows))
			for _, r := range rows {
				table = append(table, []string{r.ID, r.ProviderType, fmt.Sprintf("%t", r.Enabled)})
			}
			return printOutput(cmd.OutOrStdout(), []string{"ID", "PROVIDER_TYPE", "ENABLED"}, table, rows)
		},
	}
}

func newIntegrationGetCommand(workspaceFlag *string) *cobra.Command {
	return &cobra.Command{
		Use:   "get {integration_id}",
		Short: "Get integration",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsid))
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var rows []map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
				return err
			}
			for _, row := range rows {
				if id, _ := row["id"].(string); id == args[0] {
					table := [][]string{{fmt.Sprint(row["id"]), fmt.Sprint(row["provider_type"]), fmt.Sprint(row["enabled"])}}
					return printOutput(cmd.OutOrStdout(), []string{"ID", "PROVIDER_TYPE", "ENABLED"}, table, []map[string]any{row})
				}
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "integration %s not found\n", args[0])
			return &APIError{StatusCode: 404, Body: "integration not found"}
		},
	}
}

func newIntegrationCreateCommand(workspaceFlag *string) *cobra.Command {
	var providerType, configJSON, configFile string
	var configStdin bool
	cmd := &cobra.Command{
		Use:   "create --provider-type <type> --config-json <json>",
		Short: "Create integration",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if providerType == "" {
				return fmt.Errorf("--provider-type is required")
			}
			config, err := readJSONConfigInput(cmd, configJSON, configFile, configStdin)
			if err != nil {
				return err
			}
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			body := map[string]any{"provider_type": providerType, "config": config}
			resp, err := client.Post(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/integrations", wsid), body)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return fmt.Errorf("create integration response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("Created integration  id: %v  provider: %s", out["id"], providerType), out)
		},
	}
	cmd.Flags().StringVar(&providerType, "provider-type", "", "Provider type")
	cmd.Flags().StringVar(&configJSON, "config-json", "", "Integration config as JSON")
	cmd.Flags().StringVar(&configFile, "config-file", "", "Integration config from JSON file")
	cmd.Flags().BoolVar(&configStdin, "config-stdin", false, "Read integration config JSON from stdin")
	_ = cmd.Flags().MarkDeprecated("config-json", "use --config-file or --config-stdin; will be removed in v1.0.0")
	_ = cmd.RegisterFlagCompletionFunc("provider-type", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return []string{"slack", "webhook", "email"}, cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

func newIntegrationUpdateCommand(workspaceFlag *string) *cobra.Command {
	var configJSON, configFile string
	var configStdin bool
	cmd := &cobra.Command{
		Use:   "update {integration_id} --config-json <json>",
		Short: "Update integration",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := readJSONConfigInput(cmd, configJSON, configFile, configStdin)
			if err != nil {
				return err
			}
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Patch(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s", wsid, args[0]), map[string]any{"config": config})
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return fmt.Errorf("update integration response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("Updated integration  id: %s", args[0]), out)
		},
	}
	cmd.Flags().StringVar(&configJSON, "config-json", "", "Integration config as JSON")
	cmd.Flags().StringVar(&configFile, "config-file", "", "Integration config from JSON file")
	cmd.Flags().BoolVar(&configStdin, "config-stdin", false, "Read integration config JSON from stdin")
	_ = cmd.Flags().MarkDeprecated("config-json", "use --config-file or --config-stdin; will be removed in v1.0.0")
	return cmd
}

func newIntegrationEnableCommand(workspaceFlag *string, enable bool) *cobra.Command {
	use := "enable"
	short := "Enable integration"
	if !enable {
		use = "disable"
		short = "Disable integration"
	}
	var yes bool
	cmd := &cobra.Command{
		Use:   use + " {integration_id}",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !enable {
				if err := confirmDestructive(cmd.OutOrStdout(), cmd.InOrStdin(), fmt.Sprintf("Disable integration %s? [y/N]", args[0]), yes); err != nil {
					return err
				}
			}
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			_, err = client.Patch(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/enabled", wsid, args[0]), map[string]any{"enabled": enable})
			if err != nil {
				return err
			}
			state := "enabled"
			if !enable {
				state = "disabled"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "integration %s %s\n", args[0], state)
			return nil
		},
	}
	if !enable {
		cmd.Flags().BoolVar(&yes, "yes", false, "Confirm destructive operation")
	}
	return cmd
}

func newIntegrationDeleteCommand(workspaceFlag *string) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete {integration_id}",
		Short: "Delete integration",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := confirmDestructive(cmd.OutOrStdout(), cmd.InOrStdin(), fmt.Sprintf("Delete integration %s? [y/N]", args[0]), yes); err != nil {
				return err
			}
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			_, err = client.Delete(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s", wsid, args[0]))
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "integration %s deleted\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm destructive operation")
	return cmd
}

func newIntegrationTestCommand(workspaceFlag *string) *cobra.Command {
	return &cobra.Command{
		Use:   "test {integration_id}",
		Short: "Send test integration notification",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			_, err = client.Post(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/integrations/%s/test", wsid, args[0]), map[string]any{})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Test notification sent for integration %s\n", args[0])
			return nil
		},
	}
}

func newAccountIntegrationCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "account-integration", Aliases: []string{"account-int"}, Short: "Manage account integrations"}
	cmd.AddCommand(newAccountIntegrationListCommand())
	cmd.AddCommand(newAccountIntegrationGetCommand())
	cmd.AddCommand(newAccountIntegrationConfigureCommand())
	cmd.AddCommand(newAccountIntegrationDeleteCommand())
	return cmd
}

func newAccountIntegrationListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List account integrations",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), "/api/v1/account/integrations")
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var rows []struct {
				ProviderType string `json:"provider_type"`
				Enabled      bool   `json:"enabled"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
				return err
			}
			table := make([][]string, 0, len(rows))
			for _, r := range rows {
				table = append(table, []string{r.ProviderType, fmt.Sprintf("%t", r.Enabled)})
			}
			return printOutput(cmd.OutOrStdout(), []string{"PROVIDER_TYPE", "ENABLED"}, table, rows)
		},
	}
}

func newAccountIntegrationGetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "get {provider_type}",
		Short: "Get account integration",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), fmt.Sprintf("/api/v1/account/integrations/%s", args[0]))
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return err
			}
			table := [][]string{{fmt.Sprint(out["provider_type"]), fmt.Sprint(out["enabled"])}}
			return printOutput(cmd.OutOrStdout(), []string{"PROVIDER_TYPE", "ENABLED"}, table, []map[string]any{out})
		},
	}
}

func newAccountIntegrationConfigureCommand() *cobra.Command {
	var providerType, configJSON, configFile string
	var configStdin bool
	cmd := &cobra.Command{
		Use:   "configure --provider-type <type> --config-json <json>",
		Short: "Configure account integration",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if providerType == "" {
				return fmt.Errorf("--provider-type is required")
			}
			config, err := readJSONConfigInput(cmd, configJSON, configFile, configStdin)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Put(cmd.Context(), fmt.Sprintf("/api/v1/account/integrations/%s", providerType), map[string]any{"config": config})
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return fmt.Errorf("configure account integration response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("Configured account integration  provider: %s", providerType), out)
		},
	}
	cmd.Flags().StringVar(&providerType, "provider-type", "", "Provider type")
	cmd.Flags().StringVar(&configJSON, "config-json", "", "Integration config as JSON")
	cmd.Flags().StringVar(&configFile, "config-file", "", "Integration config from JSON file")
	cmd.Flags().BoolVar(&configStdin, "config-stdin", false, "Read integration config JSON from stdin")
	_ = cmd.Flags().MarkDeprecated("config-json", "use --config-file or --config-stdin; will be removed in v1.0.0")
	_ = cmd.RegisterFlagCompletionFunc("provider-type", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return []string{"slack", "email"}, cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

func readJSONConfigInput(cmd *cobra.Command, configJSON, configFile string, configStdin bool) (any, error) {
	provided := 0
	if strings.TrimSpace(configJSON) != "" {
		provided++
	}
	if strings.TrimSpace(configFile) != "" {
		provided++
	}
	if configStdin {
		provided++
	}
	if provided == 0 {
		return nil, fmt.Errorf("provide one of --config-json, --config-file, or --config-stdin")
	}
	if provided > 1 {
		return nil, fmt.Errorf("provide only one of --config-json, --config-file, or --config-stdin")
	}

	var raw []byte
	if strings.TrimSpace(configJSON) != "" {
		raw = []byte(configJSON)
	} else if strings.TrimSpace(configFile) != "" {
		b, err := os.ReadFile(configFile)
		if err != nil {
			return nil, fmt.Errorf("read --config-file: %w", err)
		}
		raw = b
	} else {
		b, err := io.ReadAll(bufio.NewReader(cmd.InOrStdin()))
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read --config-stdin: %w", err)
		}
		raw = b
	}

	var config any
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, fmt.Errorf("invalid integration config JSON: %w", err)
	}
	return config, nil
}

func newAccountIntegrationDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete {provider_type}",
		Short: "Delete account integration",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := confirmDestructive(cmd.OutOrStdout(), cmd.InOrStdin(), fmt.Sprintf("Delete account integration %s? [y/N]", args[0]), yes); err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			_, err = client.Delete(cmd.Context(), fmt.Sprintf("/api/v1/account/integrations/%s", args[0]))
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "account integration %s deleted\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm destructive operation")
	return cmd
}
