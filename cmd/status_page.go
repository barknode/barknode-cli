package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func newStatusPageCommand() *cobra.Command {
	var workspaceFlag string
	cmd := &cobra.Command{
		Use:   "status-page",
		Short: "Manage workspace status page",
		Long:  "Status page is a singleton per workspace. Use 'configure' to create, 'update' to modify, 'show' to inspect.",
	}
	cmd.PersistentFlags().StringVar(&workspaceFlag, "workspace", "", "Workspace ID")
	cmd.PersistentFlags().StringVar(&outputFormat, "output", "table", "Output format: table|json")

	cmd.AddCommand(newStatusPageShowCommand(&workspaceFlag))
	cmd.AddCommand(newStatusPageConfigureCommand(&workspaceFlag))
	cmd.AddCommand(newStatusPageUpdateCommand(&workspaceFlag))
	cmd.AddCommand(newStatusPageRemoveCommand(&workspaceFlag))
	return cmd
}

func newStatusPageShowCommand(workspaceFlag *string) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show status page",
		RunE: func(cmd *cobra.Command, _ []string) error {
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/status-page", wsid))
			if err != nil {
				if ae, ok := err.(*APIError); ok && ae.StatusCode == 404 {
					fmt.Fprintln(cmd.ErrOrStderr(), "no status page configured for this workspace")
				}
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return err
			}
			row := [][]string{{fmt.Sprint(out["name"]), fmt.Sprint(out["slug"]), fmt.Sprint(out["title"]), fmt.Sprint(out["is_public"])}}
			return printOutput(cmd.OutOrStdout(), []string{"NAME", "SLUG", "TITLE", "PUBLIC"}, row, []map[string]any{out})
		},
	}
}

func newStatusPageConfigureCommand(workspaceFlag *string) *cobra.Command {
	var name, slug, title string
	var isPublic bool
	cmd := &cobra.Command{
		Use:   "configure --name <n> --slug <s> [--title <t>] [--public]",
		Short: "Configure status page",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if name == "" || slug == "" {
				return fmt.Errorf("--name and --slug are required")
			}
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			body := map[string]any{"name": name, "slug": slug, "is_public": isPublic}
			if title != "" {
				body["title"] = title
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Post(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/status-page", wsid), body)
			if err != nil {
				if ae, ok := err.(*APIError); ok && ae.StatusCode == 409 {
					fmt.Fprintln(cmd.ErrOrStderr(), "Status page already exists. Use 'barknode status-page update' to modify it.")
				}
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return fmt.Errorf("configure status page response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("Configured status page  slug: %s", slug), out)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Status page name")
	cmd.Flags().StringVar(&slug, "slug", "", "Status page slug")
	cmd.Flags().StringVar(&title, "title", "", "Status page title")
	cmd.Flags().BoolVar(&isPublic, "public", false, "Set status page public")
	return cmd
}

func newStatusPageUpdateCommand(workspaceFlag *string) *cobra.Command {
	var name, title string
	var public bool
	var noPublic bool
	cmd := &cobra.Command{
		Use:   "update [--name <n>] [--title <t>] [--public|--no-public]",
		Short: "Update status page",
		RunE: func(cmd *cobra.Command, _ []string) error {
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			body := map[string]any{}
			if cmd.Flags().Changed("name") {
				body["name"] = name
			}
			if cmd.Flags().Changed("title") {
				body["title"] = title
			}
			if cmd.Flags().Changed("public") {
				body["is_public"] = public
			}
			if cmd.Flags().Changed("no-public") && noPublic {
				body["is_public"] = false
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Patch(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/status-page", wsid), body)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return fmt.Errorf("update status page response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), "Updated status page", out)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Status page name")
	cmd.Flags().StringVar(&title, "title", "", "Status page title")
	cmd.Flags().BoolVar(&public, "public", false, "Set status page public")
	cmd.Flags().BoolVar(&noPublic, "no-public", false, "Set status page private")
	return cmd
}

func newStatusPageRemoveCommand(workspaceFlag *string) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "remove",
		Short: "Remove status page",
		RunE: func(cmd *cobra.Command, _ []string) error {
			wsid, err := resolveWorkspaceID(*workspaceFlag)
			if err != nil {
				return err
			}
			if err := confirmDestructive(cmd.OutOrStdout(), cmd.InOrStdin(), "Remove status page? [y/N]", yes); err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			_, err = client.Delete(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/status-page", wsid))
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "status page removed")
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm destructive operation")
	return cmd
}
