package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func newMaintenanceWindowCommand() *cobra.Command {
	var workspaceFlag string
	cmd := &cobra.Command{Use: "maintenance-window", Aliases: []string{"mw"}, Short: "Manage maintenance windows"}
	cmd.PersistentFlags().StringVar(&workspaceFlag, "workspace", "", "Workspace ID")
	cmd.PersistentFlags().StringVar(&outputFormat, "output", "table", "Output format: table|json")

	cmd.AddCommand(newMaintenanceWindowListCommand(&workspaceFlag))
	cmd.AddCommand(newMaintenanceWindowGetCommand(&workspaceFlag))
	cmd.AddCommand(newMaintenanceWindowCreateCommand(&workspaceFlag))
	cmd.AddCommand(newMaintenanceWindowUpdateCommand(&workspaceFlag))
	cmd.AddCommand(newMaintenanceWindowDeleteCommand(&workspaceFlag))
	return cmd
}

func newMaintenanceWindowListCommand(workspaceFlag *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List maintenance windows",
		RunE: func(cmd *cobra.Command, _ []string) error {
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/maintenance-windows", wsid))
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var rows []struct {
				ID      string `json:"id"`
				Name    string `json:"name"`
				StartAt string `json:"start_at"`
				EndAt   string `json:"end_at"`
				CheckID string `json:"check_id"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
				return err
			}

			table := make([][]string, 0, len(rows))
			for _, r := range rows {
				scope := "workspace"
				if r.CheckID != "" {
					scope = "check:" + r.CheckID
				}
				table = append(table, []string{r.ID, r.Name, r.StartAt, r.EndAt, scope})
			}
			return printOutput(cmd.OutOrStdout(), []string{"ID", "NAME", "START_AT", "END_AT", "SCOPE"}, table, rows)
		},
	}
}

func newMaintenanceWindowGetCommand(workspaceFlag *string) *cobra.Command {
	return &cobra.Command{
		Use:   "get {id}",
		Short: "Get maintenance window",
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
			resp, err := client.Get(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/maintenance-windows", wsid))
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
					scope := "workspace"
					if cid, _ := row["check_id"].(string); cid != "" {
						scope = "check:" + cid
					}
					table := [][]string{{fmt.Sprint(row["id"]), fmt.Sprint(row["name"]), fmt.Sprint(row["start_at"]), fmt.Sprint(row["end_at"]), scope}}
					return printOutput(cmd.OutOrStdout(), []string{"ID", "NAME", "START_AT", "END_AT", "SCOPE"}, table, []map[string]any{row})
				}
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "maintenance window %s not found\n", args[0])
			return &APIError{StatusCode: 404, Body: "maintenance window not found"}
		},
	}
}

func newMaintenanceWindowCreateCommand(workspaceFlag *string) *cobra.Command {
	var name, startAt, endAt, checkID string
	cmd := &cobra.Command{
		Use:   "create --name <n> --start-at <RFC3339> --end-at <RFC3339> [--check-id <id>]",
		Short: "Create maintenance window",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if name == "" || startAt == "" || endAt == "" {
				return fmt.Errorf("--name, --start-at, and --end-at are required")
			}
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			body := map[string]any{"name": name, "start_at": startAt, "end_at": endAt}
			if checkID != "" {
				body["check_id"] = checkID
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Post(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/maintenance-windows", wsid), body)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return fmt.Errorf("create maintenance window response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("Created maintenance window  id: %v  name: %s", out["id"], name), out)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Maintenance window name")
	cmd.Flags().StringVar(&startAt, "start-at", "", "Start time (RFC3339)")
	cmd.Flags().StringVar(&endAt, "end-at", "", "End time (RFC3339)")
	cmd.Flags().StringVar(&checkID, "check-id", "", "Check ID scope override")
	return cmd
}

func newMaintenanceWindowUpdateCommand(workspaceFlag *string) *cobra.Command {
	var name, startAt, endAt, checkID string
	cmd := &cobra.Command{
		Use:   "update {id} [--name <n>] [--start-at <RFC3339>] [--end-at <RFC3339>] [--check-id <id>]",
		Short: "Update maintenance window",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			body := map[string]any{}
			if cmd.Flags().Changed("name") {
				body["name"] = name
			}
			if cmd.Flags().Changed("start-at") {
				body["start_at"] = startAt
			}
			if cmd.Flags().Changed("end-at") {
				body["end_at"] = endAt
			}
			if cmd.Flags().Changed("check-id") {
				body["check_id"] = checkID
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Patch(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/maintenance-windows/%s", wsid, args[0]), body)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return fmt.Errorf("update maintenance window response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("Updated maintenance window  id: %s", args[0]), out)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Maintenance window name")
	cmd.Flags().StringVar(&startAt, "start-at", "", "Start time (RFC3339)")
	cmd.Flags().StringVar(&endAt, "end-at", "", "End time (RFC3339)")
	cmd.Flags().StringVar(&checkID, "check-id", "", "Check ID scope override")
	return cmd
}

func newMaintenanceWindowDeleteCommand(workspaceFlag *string) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete {id}",
		Short: "Delete maintenance window",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			if err := confirmDestructive(cmd.OutOrStdout(), cmd.InOrStdin(), fmt.Sprintf("Delete maintenance window %s? [y/N]", args[0]), yes); err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			_, err = client.Delete(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/maintenance-windows/%s", wsid, args[0]))
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "maintenance window deleted")
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm destructive operation")
	return cmd
}
