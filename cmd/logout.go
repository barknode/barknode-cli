package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/zalando/go-keyring"
	"golang.org/x/term"
)

func newLogoutCommand() *cobra.Command {
	var clientID string

	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Remove stored authentication credentials",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if clientID == "" {
				stored, _ := loadStoredTokenForRevocation()
				if stored != nil && strings.TrimSpace(stored.RefreshToken) != "" {
					if err := revokeRefreshToken(cmd.Context(), appConfig, stored.RefreshToken); err != nil {
						fmt.Fprintf(cmd.ErrOrStderr(), "WARNING: token revocation failed: %v\n", err)
					}
				}

				keyringErr := keyringDelete(keyringService, keyringUser)
				_ = keyringDelete(keyringService, keyringRefresh)
				_ = keyringDelete(keyringService, keyringRefreshExp)
				keyringOK := keyringErr == nil || errors.Is(keyringErr, keyring.ErrNotFound)

				fileOK := true
				if p, err := credentialsPath(); err == nil {
					if _, statErr := os.Stat(p); statErr == nil {
						if rmErr := os.Remove(p); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
							fileOK = false
						}
					} else if !errors.Is(statErr, os.ErrNotExist) {
						fileOK = false
					}
				}

				appConfig.ClientID = ""
				configErr := SaveConfig(appConfig, configFile)
				configOK := configErr == nil
				if !configOK {
					fmt.Fprintf(cmd.ErrOrStderr(), "WARNING: failed to persist config cleanup: %v\n", configErr)
				}

				if !(keyringOK || fileOK) {
					return fmt.Errorf("logout failed: unable to clear both keyring and credential file")
				}

				fmt.Fprintln(cmd.OutOrStdout(), "Logged out")
				return nil
			}

			stored, _ := loadStoredTokenForRevocation()
			if stored != nil && strings.TrimSpace(stored.RefreshToken) != "" {
				if err := revokeRefreshToken(cmd.Context(), appConfig, stored.RefreshToken); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "WARNING: token revocation failed: %v\n", err)
				}
			}

			keyringErr := keyringDelete(keyringService, keyringUser)
			_ = keyringDelete(keyringService, keyringRefresh)
			_ = keyringDelete(keyringService, keyringRefreshExp)
			keyringOK := keyringErr == nil || errors.Is(keyringErr, keyring.ErrNotFound)
			fileOK := true
			configOK := true

			if p, err := credentialsPath(); err == nil {
				if _, statErr := os.Stat(p); statErr == nil {
					if canModifyStoredCredentials() {
						err = modifyStoredTokenIfExists(func(st *storedToken) error {
							st.RefreshToken = ""
							st.RefreshTokenExp = 0
							if st.MachineClientSecrets != nil {
								delete(st.MachineClientSecrets, clientID)
							}
							if st.MachineClientTokens != nil {
								delete(st.MachineClientTokens, clientID)
							}
							if st.MachineClientTokenExps != nil {
								delete(st.MachineClientTokenExps, clientID)
							}
							return nil
						})
						if err != nil {
							return err
						}
					}
				} else if !errors.Is(statErr, os.ErrNotExist) {
					fileOK = false
				}
			}

			if appConfig.ClientID == clientID {
				appConfig.ClientID = ""
				if err := SaveConfig(appConfig, configFile); err != nil {
					configOK = false
					fmt.Fprintf(cmd.ErrOrStderr(), "WARNING: failed to persist config cleanup: %v\n", err)
				}
			}

			if !(keyringOK || fileOK) {
				return fmt.Errorf("logout failed: unable to clear both keyring and credential file")
			}
			if !configOK {
				// warning already emitted
			}

			fmt.Fprintln(cmd.OutOrStdout(), "Logged out")
			return nil
		},
	}
	cmd.Flags().StringVar(&clientID, "client-id", "", "Machine client ID to remove from encrypted store")
	return cmd
}

func revokeRefreshToken(ctx context.Context, cfg Config, refreshToken string) error {
	if strings.TrimSpace(refreshToken) == "" || strings.TrimSpace(cfg.KeycloakURL) == "" {
		return nil
	}
	realm := cfg.Realm
	if realm == "" {
		realm = "barknode"
	}
	revokeURL := strings.TrimRight(cfg.KeycloakURL, "/") + "/realms/" + realm + "/protocol/openid-connect/revoke"
	form := url.Values{}
	form.Set("token", refreshToken)
	form.Set("token_type_hint", "refresh_token")
	if strings.TrimSpace(cfg.ClientID) != "" {
		form.Set("client_id", cfg.ClientID)
	} else {
		form.Set("client_id", "barknode-cli")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, revokeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	hc := &http.Client{Timeout: 15 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("revocation endpoint returned status %d", resp.StatusCode)
	}
	return nil
}

func loadStoredTokenForRevocation() (*storedToken, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return nil, nil
	}
	st, err := readStoredTokenForLookup()
	if err != nil {
		return nil, err
	}
	return st, nil
}

func canModifyStoredCredentials() bool {
	if term.IsTerminal(int(os.Stdin.Fd())) {
		return true
	}
	if allowStdinPassphrase {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(os.Getenv("BARKNODE_ALLOW_STDIN_PASSPHRASE")), "true")
}
