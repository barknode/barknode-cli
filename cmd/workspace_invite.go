package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func newWorkspaceInviteCommand() *cobra.Command {
	var email string
	cmd := &cobra.Command{
		Use:   "invite",
		Short: "Invite a user to this workspace by email",
		Long:  "Sends an email invitation. Manage pending invitations via the Barknode dashboard.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("unknown command %q for \"invite\"", args[0])
			}
			if email == "" {
				return fmt.Errorf("--email is required")
			}
			wsid, err := resolveWorkspaceID(workspaceIDFlag)
			if err != nil {
				return err
			}
			client, err := apiClientFromConfig()
			if err != nil {
				return err
			}
			resp, err := client.Post(cmd.Context(), fmt.Sprintf("/api/v1/workspaces/%s/members", wsid), map[string]string{"email": email})
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			var payload map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
				return fmt.Errorf("invite workspace member response decode failed (status %d): %w", resp.StatusCode, err)
			}
			return printMutationResult(cmd.OutOrStdout(), fmt.Sprintf("Invitation sent  email: %s", email), payload)
		},
	}
	cmd.Flags().StringVar(&email, "email", "", "Email address to invite")
	return cmd
}
