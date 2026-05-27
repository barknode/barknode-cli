package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

var workspaceIDFlag string

func newWorkspaceCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "workspace", Short: "Manage workspaces"}
	cmd.PersistentFlags().StringVar(&workspaceIDFlag, "workspace", "", "Workspace ID")
	cmd.PersistentFlags().StringVar(&outputFormat, "output", "table", "Output format: table|json")
	cmd.AddCommand(newWorkspaceListCommand())
	cmd.AddCommand(newWorkspaceCreateCommand())
	cmd.AddCommand(newWorkspaceDeleteCommand())
	cmd.AddCommand(newWorkspaceMemberCommand())
	cmd.AddCommand(newWorkspaceInviteCommand())
	return cmd
}

func newWorkspaceListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List workspaces",
		RunE: func(cmd *cobra.Command, _ []string) error {
			outputFormat = strings.ToLower(outputFormat)
			if outputFormat != "table" && outputFormat != "json" {
				return fmt.Errorf("unsupported output format %q", outputFormat)
			}

			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), "/api/v1/workspaces")
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var rows []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
				Slug string `json:"slug"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
				return err
			}

			tableRows := make([][]string, 0, len(rows))
			for _, row := range rows {
				tableRows = append(tableRows, []string{row.ID, row.Name, row.Slug})
			}

			return printOutput(cmd.OutOrStdout(), []string{"ID", "NAME", "SLUG"}, tableRows, rows)
		},
	}
}

func newWorkspaceCreateCommand() *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create workspace",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if name == "" {
				return fmt.Errorf("--name is required")
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Post(cmd.Context(), "/api/v1/workspaces", map[string]string{"name": name})
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			_, _ = io.Copy(cmd.OutOrStdout(), resp.Body)
			fmt.Fprintln(cmd.OutOrStdout())
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Workspace name")
	return cmd
}

func newWorkspaceDeleteCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "delete {id}",
		Short: "Delete workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			_, err = client.Delete(cmd.Context(), "/api/v1/workspaces/"+args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "workspace %s deleted\n", args[0])
			return nil
		},
	}
}

func apiClientFromConfig() (*APIClient, error) {
	if appConfig.APIURL == "" {
		return nil, fmt.Errorf("api_url is required in config or BARKNODE_API_URL")
	}
	token, err := resolveAccessToken(false)
	if err != nil {
		return nil, err
	}
	return NewAPIClient(&appConfig, appConfig.APIURL, token)
}
