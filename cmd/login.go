package cmd

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func newLoginCommand() *cobra.Command {
	var noKeyring bool
	var tokenFromEnv bool
	var clientID string
	var clientSecret string
	var clientSecretStdin bool
	var clientSecretFile string

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate barknode CLI",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if shouldUseEnvToken(tokenFromEnv) {
				if os.Getenv("BARKNODE_ACCESS_TOKEN") == "" {
					return fmt.Errorf("BARKNODE_ACCESS_TOKEN is required when --token-from-env or CI mode is enabled")
				}
				fmt.Fprintln(cmd.OutOrStdout(), "Using token from environment; skipping persistence")
				return nil
			}

			providedSecretMethods := 0
			if strings.TrimSpace(clientSecret) != "" {
				providedSecretMethods++
			}
			if clientSecretStdin {
				providedSecretMethods++
			}
			if strings.TrimSpace(clientSecretFile) != "" {
				providedSecretMethods++
			}
			if providedSecretMethods > 1 {
				return fmt.Errorf("provide only one of --client-secret, --client-secret-stdin, or --client-secret-file")
			}
			if clientSecretStdin {
				secret, err := readClientSecretFromStdin(cmd.ErrOrStderr())
				if err != nil {
					return err
				}
				clientSecret = secret
			}
			if strings.TrimSpace(clientSecretFile) != "" {
				secret, err := readClientSecretFromFile(clientSecretFile)
				if err != nil {
					return err
				}
				clientSecret = secret
			}

			if clientID != "" || clientSecret != "" {
				if clientID == "" || clientSecret == "" {
					return fmt.Errorf("--client-id and exactly one client secret source must be provided together")
				}
				token, err := clientCredentialsFlow(cmd.Context(), appConfig, clientID, clientSecret)
				if err != nil {
					return err
				}
				exp, err := parseJWTExp(token)
				if err != nil {
					return fmt.Errorf("failed parsing access token exp: %w", err)
				}

				if err := StoreMachineClientSecret(clientID, clientSecret, noKeyring); err != nil {
					return err
				}
				if err := StoreMachineClientToken(clientID, token, exp, noKeyring); err != nil {
					return err
				}

				appConfig.ClientID = clientID
				if err := SaveConfig(appConfig, configFile); err != nil {
					return err
				}

				fmt.Fprintf(cmd.OutOrStdout(), "Login succeeded (machine client %s persisted)\n", clientID)
				return nil
			}

			token, refreshToken, refreshExpiresIn, err := deviceAuthorizationFlow(cmd.Context(), appConfig, cmd.OutOrStdout())
			if err != nil {
				return err
			}

			if err := storeAccessToken(token, refreshToken, refreshExpiresIn, noKeyring); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Login succeeded")
			return nil
		},
	}

	cmd.Flags().BoolVar(&noKeyring, "no-keyring", false, "Disable OS keyring usage")
	cmd.Flags().BoolVar(&tokenFromEnv, "token-from-env", false, "Use BARKNODE_ACCESS_TOKEN and skip persistence")
	cmd.Flags().StringVar(&clientID, "client-id", "", "Client credentials client_id")
	cmd.Flags().StringVar(&clientSecret, "client-secret", "", "Client credentials client_secret")
	cmd.Flags().BoolVar(&clientSecretStdin, "client-secret-stdin", false, "Read client secret from stdin/terminal prompt")
	cmd.Flags().StringVar(&clientSecretFile, "client-secret-file", "", "Read client secret from file")
	_ = cmd.Flags().MarkDeprecated("client-secret", "use --client-secret-stdin or --client-secret-file; will be removed in v1.0.0")
	return cmd
}

func readClientSecretFromStdin(promptWriter io.Writer) (string, error) {
	if term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprint(promptWriter, "Enter client secret: ")
		raw, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(promptWriter)
		if err != nil {
			return "", err
		}
		secret := strings.TrimSpace(string(raw))
		if secret == "" {
			return "", fmt.Errorf("client secret must not be empty")
		}
		return secret, nil
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	secret := strings.TrimRight(line, "\r\n\t ")
	if strings.TrimSpace(secret) == "" {
		return "", fmt.Errorf("client secret must not be empty")
	}
	return secret, nil
}

func readClientSecretFromFile(path string) (string, error) {
	clean := filepath.Clean(path)
	fi, err := os.Lstat(clean)
	if err != nil {
		return "", err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("client secret file must not be a symlink")
	}
	if fi.Mode().Perm()&0o004 != 0 {
		return "", fmt.Errorf("client secret file is world-readable; chmod 600 first")
	}
	raw, err := os.ReadFile(clean)
	if err != nil {
		return "", err
	}
	secret := strings.TrimSpace(string(raw))
	for i := range raw {
		raw[i] = 0
	}
	if secret == "" {
		return "", fmt.Errorf("client secret file is empty")
	}
	return secret, nil
}

func parseJWTExp(token string) (int64, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, fmt.Errorf("invalid JWT format")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0, err
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return 0, err
	}
	if claims.Exp == 0 {
		return 0, fmt.Errorf("token exp claim missing")
	}
	return claims.Exp, nil
}

func deviceAuthorizationFlow(ctx context.Context, cfg Config, out io.Writer) (string, string, int64, error) {
	if cfg.KeycloakURL == "" {
		return "", "", 0, fmt.Errorf("keycloak_url must be configured")
	}
	realm := cfg.Realm
	if realm == "" {
		realm = "barknode"
	}

	authURL := strings.TrimRight(cfg.KeycloakURL, "/") + "/realms/" + realm + "/protocol/openid-connect/auth/device"
	tokenURL := strings.TrimRight(cfg.KeycloakURL, "/") + "/realms/" + realm + "/protocol/openid-connect/token"

	form := url.Values{}
	form.Set("client_id", "barknode-cli")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, authURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	hc := &http.Client{Timeout: 15 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return "", "", 0, fmt.Errorf("device auth start failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var device struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		Interval        int64  `json:"interval"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&device); err != nil {
		return "", "", 0, err
	}
	if device.Interval <= 0 {
		device.Interval = 5
	}

	fmt.Fprintf(out, "Open %s and enter code: %s\n", device.VerificationURI, device.UserCode)

	for {
		select {
		case <-ctx.Done():
			return "", "", 0, ctx.Err()
		case <-time.After(time.Duration(device.Interval) * time.Second):
		}

		pollForm := url.Values{}
		pollForm.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")
		pollForm.Set("client_id", "barknode-cli")
		pollForm.Set("device_code", device.DeviceCode)

		pollReq, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(pollForm.Encode()))
		if err != nil {
			return "", "", 0, err
		}
		pollReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		pollResp, err := hc.Do(pollReq)
		if err != nil {
			return "", "", 0, err
		}

		body, _ := io.ReadAll(pollResp.Body)
		pollResp.Body.Close()

		if pollResp.StatusCode == http.StatusBadRequest {
			var e struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(body, &e)
			if e.Error == "authorization_pending" || e.Error == "slow_down" {
				continue
			}
			return "", "", 0, fmt.Errorf("device authorization failed: %s", strings.TrimSpace(string(body)))
		}
		if pollResp.StatusCode >= 300 {
			return "", "", 0, fmt.Errorf("token poll failed (%d): %s", pollResp.StatusCode, strings.TrimSpace(string(body)))
		}

		var tok struct {
			AccessToken    string `json:"access_token"`
			RefreshToken   string `json:"refresh_token"`
			RefreshExpires int64  `json:"refresh_expires_in"`
		}
		if err := json.Unmarshal(body, &tok); err != nil {
			return "", "", 0, err
		}
		if tok.AccessToken == "" {
			return "", "", 0, fmt.Errorf("token response missing access_token")
		}
		return tok.AccessToken, tok.RefreshToken, tok.RefreshExpires, nil
	}
}

func clientCredentialsFlow(ctx context.Context, cfg Config, clientID, clientSecret string) (string, error) {
	if cfg.KeycloakURL == "" {
		return "", fmt.Errorf("keycloak_url must be configured")
	}
	realm := cfg.Realm
	if realm == "" {
		realm = "barknode"
	}
	tokenURL := strings.TrimRight(cfg.KeycloakURL, "/") + "/realms/" + realm + "/protocol/openid-connect/token"

	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	hc := &http.Client{Timeout: 15 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("client credentials login failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return "", err
	}
	if tok.AccessToken == "" {
		return "", fmt.Errorf("token response missing access_token")
	}
	return tok.AccessToken, nil
}
