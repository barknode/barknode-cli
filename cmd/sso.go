package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func newSSOCommand() *cobra.Command {
	var orgID string
	cmd := &cobra.Command{
		Use:   "sso",
		Short: "Manage organization SSO settings",
		Long:  "Manage SSO settings for a Barknode organization. Use --org-id to specify which organization to manage.",
	}
	cmd.PersistentFlags().StringVar(&orgID, "org-id", "", "Organization ID (required)")
	cmd.PersistentFlags().StringVar(&outputFormat, "output", "table", "Output format: table|json")

	cmd.AddCommand(newSSOShowCommand(&orgID))
	cmd.AddCommand(newSSOConfigureCommand(&orgID))
	cmd.AddCommand(newSSOUpdateCommand(&orgID))
	cmd.AddCommand(newSSOSetCommand(&orgID))
	cmd.AddCommand(newSSODisableCommand(&orgID))
	return cmd
}

func newSSOShowCommand(orgID *string) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show SSO configuration for an organization",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if *orgID == "" {
				return fmt.Errorf("--org-id is required")
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Get(cmd.Context(), fmt.Sprintf("/api/v1/orgs/%s/sso", *orgID))
			if err != nil {
				if ae, ok := err.(*APIError); ok && ae.StatusCode == 404 {
					fmt.Fprintln(cmd.ErrOrStderr(), "no SSO configuration found")
				}
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return err
			}
			row := [][]string{{fmt.Sprint(out["provider_type"]), fmt.Sprint(out["metadata_url"])}}
			return printOutput(cmd.OutOrStdout(), []string{"PROVIDER_TYPE", "METADATA_URL"}, row, []map[string]any{out})
		},
	}
}

func newSSOConfigureCommand(orgID *string) *cobra.Command {
	var providerType, metadataURL string
	cmd := &cobra.Command{
		Use:   "configure --provider-type <type> --metadata-url <url>",
		Short: "Configure SSO for an organization",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if *orgID == "" {
				return fmt.Errorf("--org-id is required")
			}
			if providerType == "" || metadataURL == "" {
				return fmt.Errorf("--provider-type and --metadata-url are required")
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Post(cmd.Context(), fmt.Sprintf("/api/v1/orgs/%s/sso", *orgID), map[string]any{"provider_type": providerType, "metadata_url": metadataURL})
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return fmt.Errorf("configure sso response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("Configured SSO  provider: %s", providerType), out)
		},
	}
	cmd.Flags().StringVar(&providerType, "provider-type", "", "Provider type")
	cmd.Flags().StringVar(&metadataURL, "metadata-url", "", "Metadata URL")
	_ = cmd.RegisterFlagCompletionFunc("provider-type", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return []string{"saml", "oidc"}, cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

func newSSOUpdateCommand(orgID *string) *cobra.Command {
	var metadataURL string
	cmd := &cobra.Command{
		Use:   "update --metadata-url <url>",
		Short: "Update SSO metadata URL for an organization",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if *orgID == "" {
				return fmt.Errorf("--org-id is required")
			}
			if metadataURL == "" {
				return fmt.Errorf("--metadata-url is required")
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Patch(cmd.Context(), fmt.Sprintf("/api/v1/orgs/%s/sso", *orgID), map[string]any{"metadata_url": metadataURL})
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return fmt.Errorf("update sso response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("Updated SSO  metadata_url: %s", metadataURL), out)
		},
	}
	cmd.Flags().StringVar(&metadataURL, "metadata-url", "", "Metadata URL")
	return cmd
}

func newSSOSetCommand(orgID *string) *cobra.Command {
	var providerType, metadataURL string
	cmd := &cobra.Command{
		Use:   "set --provider-type <type> --metadata-url <url>",
		Short: "Create or update SSO configuration for an organization",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if *orgID == "" {
				return fmt.Errorf("--org-id is required")
			}
			if providerType == "" || metadataURL == "" {
				return fmt.Errorf("--provider-type and --metadata-url are required")
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			url := fmt.Sprintf("/api/v1/orgs/%s/sso", *orgID)
			_, err = client.Get(cmd.Context(), url)
			if err != nil {
				if ae, ok := err.(*APIError); ok && ae.StatusCode == 404 {
					resp, postErr := client.Post(cmd.Context(), url, map[string]any{"provider_type": providerType, "metadata_url": metadataURL})
					if postErr != nil {
						return postErr
					}
					defer resp.Body.Close()
					var out map[string]any
					if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
						return fmt.Errorf("set sso create response decode failed (status %d): %w", resp.StatusCode, err)
					}
					return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("SSO configured  provider: %s", providerType), out)
				}
				return err
			}

			resp, patchErr := client.Patch(cmd.Context(), url, map[string]any{"provider_type": providerType, "metadata_url": metadataURL})
			if patchErr != nil {
				return patchErr
			}
			defer resp.Body.Close()
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return fmt.Errorf("set sso update response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("SSO configured  provider: %s", providerType), out)
		},
	}
	cmd.Flags().StringVar(&providerType, "provider-type", "", "Provider type")
	cmd.Flags().StringVar(&metadataURL, "metadata-url", "", "Metadata URL")
	return cmd
}

func newSSODisableCommand(orgID *string) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "disable",
		Short: "Disable SSO configuration for an organization",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if *orgID == "" {
				return fmt.Errorf("--org-id is required")
			}
			if err := confirmDestructive(cmd.OutOrStdout(), cmd.InOrStdin(), "Disable SSO configuration? [y/N]", yes); err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			_, err = client.Delete(cmd.Context(), fmt.Sprintf("/api/v1/orgs/%s/sso", *orgID))
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "SSO configuration disabled")
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Confirm destructive operation")
	return cmd
}
