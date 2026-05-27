package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func newWorkspaceMemberCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "member", Short: "Manage workspace members"}
	cmd.AddCommand(newWorkspaceMemberListCommand())
	cmd.AddCommand(newWorkspaceMemberAddCommand())
	cmd.AddCommand(newWorkspaceMemberRemoveCommand())
	return cmd
}

func newWorkspaceMemberListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List workspace members",
		RunE: func(cmd *cobra.Command, _ []string) error {
			wsid, err := resolveWorkspaceID(workspaceIDFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/members", wsid))
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var rows []struct {
				AccountID string `json:"account_id"`
				Role      string `json:"role"`
				JoinedAt  string `json:"joined_at"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
				return err
			}

			tableRows := make([][]string, 0, len(rows))
			for _, row := range rows {
				tableRows = append(tableRows, []string{row.AccountID, row.Role, row.JoinedAt})
			}
			return printOutput(cmd.OutOrStdout(), []string{"ACCOUNT_ID", "ROLE", "JOINED_AT"}, tableRows, rows)
		},
	}
}

func newWorkspaceMemberAddCommand() *cobra.Command {
	var accountID string
	cmd := &cobra.Command{
		Use:   "add --account-id <id>",
		Short: "Add an existing account as a workspace member",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if accountID == "" {
				return fmt.Errorf("--account-id is required")
			}
			wsid, err := resolveWorkspaceID(workspaceIDFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Post(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/members", wsid), map[string]string{"account_id": accountID})
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var payload map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
				return fmt.Errorf("add workspace member response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("Added member  account: %s", accountID), payload)
		},
	}
	cmd.Flags().StringVar(&accountID, "account-id", "", "Account ID to add")
	return cmd
}

func newWorkspaceMemberRemoveCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "remove {account_id}",
		Short: "Remove a workspace member",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			wsid, err := resolveWorkspaceID(workspaceIDFlag)
			if err != nil {
				return err
			}

			if err := confirmDestructive(cmd.OutOrStdout(), cmd.InOrStdin(), fmt.Sprintf("Remove workspace member %s? [y/N]", args[0]), yes); err != nil {
				return err
			}

			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			_, err = client.Delete(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/members/%s", wsid, args[0]))
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "member removed")
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm destructive operation")
	return cmd
}
