package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func newMachineClientCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "machine-client", Short: "Manage machine clients"}
	cmd.PersistentFlags().StringVar(&outputFormat, "output", "table", "Output format: table|json")
	_ = cmd.RegisterFlagCompletionFunc("output", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return []string{"table", "json"}, cobra.ShellCompDirectiveNoFileComp
	})

	cmd.AddCommand(newMachineClientListCommand())
	cmd.AddCommand(newMachineClientGetCommand())
	cmd.AddCommand(newMachineClientCreateCommand())
	cmd.AddCommand(newMachineClientDeleteCommand())
	cmd.AddCommand(newMachineClientRotateSecretCommand())
	return cmd
}

func newMachineClientListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List machine clients",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), "/api/v1/machine-clients")
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var rows []struct {
				ID          string `json:"id"`
				Name        string `json:"name"`
				ScopeType   string `json:"scope_type"`
				WorkspaceID string `json:"workspace_id"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
				return err
			}

			tableRows := make([][]string, 0, len(rows))
			for _, row := range rows {
				tableRows = append(tableRows, []string{row.ID, row.Name, row.ScopeType, row.WorkspaceID})
			}
			return printOutput(cmd.OutOrStdout(), []string{"ID", "NAME", "SCOPE_TYPE", "WORKSPACE_ID"}, tableRows, rows)
		},
	}
}

func newMachineClientGetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "get {id}",
		Short: "Get machine client",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), "/api/v1/machine-clients/"+args[0])
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var item struct {
				ID          string `json:"id"`
				Name        string `json:"name"`
				ScopeType   string `json:"scope_type"`
				WorkspaceID string `json:"workspace_id"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
				return err
			}
			rows := [][]string{{item.ID, item.Name, item.ScopeType, item.WorkspaceID}}
			return printOutput(cmd.OutOrStdout(), []string{"ID", "NAME", "SCOPE_TYPE", "WORKSPACE_ID"}, rows, []any{item})
		},
	}
}

func newMachineClientCreateCommand() *cobra.Command {
	var name, scopeType, workspace string
	cmd := &cobra.Command{
		Use:   "create --name <n> --scope-type [account|workspace] [--workspace <id>]",
		Short: "Create machine client",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if name == "" {
				return fmt.Errorf("--name is required")
			}
			if scopeType != "account" && scopeType != "workspace" {
				return fmt.Errorf("--scope-type must be one of: account, workspace")
			}

			body := map[string]any{"name": name, "scope_type": scopeType}
			if scopeType == "workspace" {
				if workspace == "" {
					return fmt.Errorf("--workspace is required when --scope-type workspace")
				}
				body["workspace_id"] = workspace
			}

			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Post(cmd.Context(), "/api/v1/machine-clients", body)
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return err
			}
			secret, _ := out["client_secret"].(string)
			delete(out, "client_secret")

			errOut := cmd.ErrOrStderr()
			fmt.Fprintln(errOut, "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
			fmt.Fprintln(errOut, "Machine Client Secret (shown once — store securely):")
			fmt.Fprintf(errOut, "  %s\n", secret)
			fmt.Fprintln(errOut, "Store this secret securely. It will not be shown again.")
			fmt.Fprintln(errOut, "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

			id, _ := out["id"].(string)
			nameOut, _ := out["name"].(string)
			if err := printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("Created machine client  id: %s  name: %s", id, nameOut), out); err != nil {
				return err
			}
			fmt.Fprintln(errOut, "Note: Keycloak propagation may take up to 10 seconds before these credentials are usable for token exchange.")
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Machine client name")
	cmd.Flags().StringVar(&scopeType, "scope-type", "account", "Scope type: account|workspace")
	cmd.Flags().StringVar(&workspace, "workspace", "", "Workspace ID (required for workspace scope)")
	_ = cmd.RegisterFlagCompletionFunc("scope-type", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return []string{"account", "workspace"}, cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

func newMachineClientDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete {id}",
		Short: "Delete machine client",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := confirmDestructive(cmd.OutOrStdout(), cmd.InOrStdin(), fmt.Sprintf("Delete machine client %s? [y/N]", args[0]), yes); err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			_, err = client.Delete(cmd.Context(), "/api/v1/machine-clients/"+args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "machine client %s deleted\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm destructive operation")
	return cmd
}

func newMachineClientRotateSecretCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "rotate-secret {id}",
		Short: "Rotate machine client secret",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := confirmDestructive(cmd.OutOrStdout(), cmd.InOrStdin(), fmt.Sprintf("Rotate machine client secret %s? [y/N]", args[0]), yes); err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Post(cmd.Context(), fmt.Sprintf("/api/v1/machine-clients/%s/rotate-secret", args[0]), map[string]any{})
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var out struct {
				ID           string `json:"id"`
				ClientSecret string `json:"client_secret"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return err
			}

			errOut := cmd.ErrOrStderr()
			fmt.Fprintln(errOut, "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
			fmt.Fprintln(errOut, "Machine Client Secret (shown once — store securely):")
			fmt.Fprintf(errOut, "  %s\n", out.ClientSecret)
			fmt.Fprintln(errOut, "Store this secret securely. It will not be shown again.")
			fmt.Fprintln(errOut, "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

			if out.ID != "" && out.ID == appConfig.ClientID {
				_ = StoreMachineClientSecret(out.ID, out.ClientSecret, false)
				_ = StoreMachineClientToken(out.ID, "", 0, false)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "machine client %s secret rotated\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm destructive operation")
	return cmd
}
