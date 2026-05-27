package cmd

import (
	"fmt"
	"os"
)

func resolveWorkspaceID(flag string) (string, error) {
	if flag != "" {
		return flag, nil
	}
	if v := os.Getenv("BARKNODE_WORKSPACE_ID"); v != "" {
		return v, nil
	}
	if appConfig.DefaultWorkspaceID != "" {
		return appConfig.DefaultWorkspaceID, nil
	}
	return "", fmt.Errorf("workspace ID required. Use --workspace <id>, set BARKNODE_WORKSPACE_ID, or run: barknode config set workspace_id <id>")
}
