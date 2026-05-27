package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

func newCheckCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "check", Short: "Manage checks"}
	cmd.PersistentFlags().StringVar(&outputFormat, "output", "table", "Output format: table|json")
	cmd.AddCommand(newCheckListCommand())
	cmd.AddCommand(newCheckCreateCommand())
	cmd.AddCommand(newCheckUpdateCommand())
	cmd.AddCommand(newCheckDeleteCommand())
	cmd.AddCommand(newCheckPauseCommand(true))
	cmd.AddCommand(newCheckPauseCommand(false))
	cmd.AddCommand(newCheckPingCommand())
	return cmd
}

func newCheckListCommand() *cobra.Command {
	var workspaceID string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List checks",
		RunE: func(cmd *cobra.Command, _ []string) error {
			outputFormat = strings.ToLower(outputFormat)
			if outputFormat != "table" && outputFormat != "json" {
				return fmt.Errorf("unsupported output format %q", outputFormat)
			}

			if workspaceID == "" {
				return fmt.Errorf("--workspace is required")
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/checks", workspaceID))
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var rows []struct {
				ID              string `json:"id"`
				Name            string `json:"name"`
				IntervalSeconds int64  `json:"interval_seconds"`
				Paused          bool   `json:"paused"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
				return err
			}

			tableRows := make([][]string, 0, len(rows))
			for _, row := range rows {
				tableRows = append(tableRows, []string{row.ID, row.Name, fmt.Sprintf("%d", row.IntervalSeconds), fmt.Sprintf("%t", row.Paused)})
			}

			return printOutput(cmd.OutOrStdout(), []string{"ID", "NAME", "INTERVAL", "PAUSED"}, tableRows, rows)
		},
	}
	cmd.Flags().StringVar(&workspaceID, "workspace", "", "Workspace ID")
	return cmd
}

func newCheckCreateCommand() *cobra.Command {
	var workspaceID, name string
	var interval int64
	var graceSeconds int
	var notificationChannel string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create check",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if workspaceID == "" || name == "" {
				return fmt.Errorf("--workspace and --name are required")
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			payload := map[string]any{
				"name":             name,
				"interval_seconds": interval,
				"grace_seconds":    graceSeconds,
			}
			if notificationChannel != "" {
				payload["notification_channel"] = notificationChannel
			}
			resp, err := client.Post(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/checks", workspaceID), payload)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			_, _ = io.Copy(cmd.OutOrStdout(), resp.Body)
			fmt.Fprintln(cmd.OutOrStdout())
			return nil
		},
	}
	cmd.Flags().StringVar(&workspaceID, "workspace", "", "Workspace ID")
	cmd.Flags().StringVar(&name, "name", "", "Check name")
	cmd.Flags().Int64Var(&interval, "interval", 60, "Check interval in seconds")
	cmd.Flags().IntVar(&graceSeconds, "grace-seconds", 0, "Grace period in seconds")
	cmd.Flags().StringVar(&notificationChannel, "notification-channel", "", "Notification channel override")
	return cmd
}

func newCheckUpdateCommand() *cobra.Command {
	var workspaceID, name string
	var interval int64
	var notificationChannel string
	cmd := &cobra.Command{
		Use:   "update {check_id}",
		Short: "Update check",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if workspaceID == "" {
				return fmt.Errorf("--workspace is required")
			}
			payload := map[string]any{}
			if name != "" {
				payload["name"] = name
			}
			if cmd.Flags().Changed("interval") {
				payload["interval_seconds"] = interval
			}
			if notificationChannel != "" {
				payload["notification_channel"] = notificationChannel
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Patch(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/checks/%s", workspaceID, args[0]), payload)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			_, _ = io.Copy(cmd.OutOrStdout(), resp.Body)
			fmt.Fprintln(cmd.OutOrStdout())
			return nil
		},
	}
	cmd.Flags().StringVar(&workspaceID, "workspace", "", "Workspace ID")
	cmd.Flags().StringVar(&name, "name", "", "Check name")
	cmd.Flags().Int64Var(&interval, "interval", 60, "Check interval in seconds")
	cmd.Flags().StringVar(&notificationChannel, "notification-channel", "", "Notification channel override")
	return cmd
}

func newCheckDeleteCommand() *cobra.Command {
	var workspaceID string
	cmd := &cobra.Command{
		Use:   "delete {check_id}",
		Short: "Delete check",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if workspaceID == "" {
				return fmt.Errorf("--workspace is required")
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			_, err = client.Delete(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/checks/%s", workspaceID, args[0]))
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "check %s deleted\n", args[0])
			return nil
		},
	}
	cmd.Flags().StringVar(&workspaceID, "workspace", "", "Workspace ID")
	return cmd
}

func newCheckPauseCommand(pause bool) *cobra.Command {
	name := "resume"
	short := "Resume check"
	if pause {
		name = "pause"
		short = "Pause check"
	}

	var workspaceID string
	cmd := &cobra.Command{
		Use:   name + " {check_id}",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if workspaceID == "" {
				return fmt.Errorf("--workspace is required")
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			payload := map[string]any{"paused": pause}
			resp, err := client.Patch(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/checks/%s", workspaceID, args[0]), payload)
			if err != nil {
				return err
			}
			resp.Body.Close()
			fmt.Fprintf(cmd.OutOrStdout(), "check %s updated paused=%t\n", args[0], pause)
			return nil
		},
	}
	cmd.Flags().StringVar(&workspaceID, "workspace", "", "Workspace ID")
	return cmd
}

func newCheckPingCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "ping {token}",
		Short: "Send unauthenticated check ping",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if appConfig.APIURL == "" {
				return fmt.Errorf("api_url is required in config or BARKNODE_API_URL")
			}
			client, err := NewAPIClient(&appConfig, appConfig.APIURL, "")
			if err != nil {
				return err
			}
			resp, err := client.PostNoAuth(cmd.Context(), "/p/"+args[0], map[string]any{})
			if err != nil {
				return err
			}
			resp.Body.Close()
			fmt.Fprintln(cmd.OutOrStdout(), "Ping accepted")
			return nil
		},
	}
}
