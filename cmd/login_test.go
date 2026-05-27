package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setStdinLines(t *testing.T, lines ...string) {
	t.Helper()
	oldStdin := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stdin pipe: %v", err)
	}
	for _, line := range lines {
		if _, err := io.WriteString(w, line+"\n"); err != nil {
			t.Fatalf("write stdin pipe: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close stdin writer: %v", err)
	}
	os.Stdin = r
	t.Cleanup(func() {
		_ = r.Close()
		os.Stdin = oldStdin
	})
}

func TestLoginCommand_DeviceFlowSuccessStoresAccessTokenOnly(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("BARKNODE_ALLOW_STDIN_PASSPHRASE", "true")

	var keyringCalls int
	var storedToken string
	oldSet := keyringSet
	keyringSet = func(_, user, value string) error {
		keyringCalls++
		if user == keyringUser {
			storedToken = value
		}
		return nil
	}
	t.Cleanup(func() { keyringSet = oldSet })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/protocol/openid-connect/auth/device"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dev-code",
				"user_code":        "user-code",
				"verification_uri": "https://verify.example",
				"interval":         1,
			})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/protocol/openid-connect/token"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "access-123",
				"refresh_token": "refresh-abc",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	oldCfg := appConfig
	appConfig = Config{KeycloakURL: server.URL, Realm: "barknode"}
	t.Cleanup(func() { appConfig = oldCfg })

	cmd := newLoginCommand()
	out := new(bytes.Buffer)
	cmd.SetOut(out)
	cmd.SetErr(out)
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("login command failed: %v", err)
	}

	if keyringCalls < 1 {
		t.Fatalf("expected keyringSet to be called at least once, got %d", keyringCalls)
	}
	if storedToken != "access-123" {
		t.Fatalf("expected stored access token access-123, got %q", storedToken)
	}
	if strings.Contains(storedToken, "refresh") {
		t.Fatalf("expected only access token to be persisted, got %q", storedToken)
	}
}

func TestLoginCommand_DeviceFlowFailureDoesNotPersist(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("BARKNODE_ALLOW_STDIN_PASSPHRASE", "true")

	oldSet := keyringSet
	keyringCalls := 0
	keyringSet = func(_, _, _ string) error {
		keyringCalls++
		return nil
	}
	t.Cleanup(func() { keyringSet = oldSet })

	tests := []struct {
		name       string
		statusCode int
	}{
		{name: "bad request", statusCode: http.StatusBadRequest},
		{name: "internal error", statusCode: http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			keyringCalls = 0

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/protocol/openid-connect/auth/device") {
					http.Error(w, "device auth failed", tc.statusCode)
					return
				}
				http.NotFound(w, r)
			}))
			defer server.Close()

			oldCfg := appConfig
			appConfig = Config{KeycloakURL: server.URL, Realm: "barknode"}
			t.Cleanup(func() { appConfig = oldCfg })

			cmd := newLoginCommand()
			out := new(bytes.Buffer)
			cmd.SetOut(out)
			cmd.SetErr(out)

			err := cmd.ExecuteContext(context.Background())
			if err == nil {
				t.Fatalf("expected login to fail for status %d", tc.statusCode)
			}
			if keyringCalls != 0 {
				t.Fatalf("expected keyringSet not to be called, got %d", keyringCalls)
			}

			credentialsFile := filepath.Join(tmpHome, ".config", "barknode", "credentials.enc")
			if _, statErr := os.Stat(credentialsFile); !os.IsNotExist(statErr) {
				t.Fatalf("expected no credentials file to be written, stat err=%v", statErr)
			}
		})
	}
}

func TestLoginCommand_ClientCredentialsNonPersistent(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("BARKNODE_ALLOW_STDIN_PASSPHRASE", "true")

	oldSet := keyringSet
	keyringCalls := 0
	keyringSet = func(_, _, _ string) error {
		keyringCalls++
		return nil
	}
	t.Cleanup(func() { keyringSet = oldSet })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/protocol/openid-connect/token") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "eyJhbGciOiJub25lIn0.eyJleHAiOjQ3MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8va2MifQ.sig"})
	}))
	defer server.Close()

	oldCfg := appConfig
	appConfig = Config{KeycloakURL: server.URL, Realm: "barknode"}
	t.Cleanup(func() { appConfig = oldCfg })
	setStdinLines(t,
		"passphrase-1",
		"passphrase-1",
		"passphrase-1",
		"passphrase-1",
		"passphrase-1",
	)

	cmd := newLoginCommand()
	cmd.SetArgs([]string{"--client-id", "svc-id", "--client-secret", "svc-secret"})
	out := new(bytes.Buffer)
	cmd.SetOut(out)
	cmd.SetErr(out)

	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("client credentials login failed: %v", err)
	}
	if keyringCalls != 0 {
		t.Fatalf("expected keyringSet not to be called, got %d", keyringCalls)
	}

	credentialsFile := filepath.Join(tmpHome, ".config", "barknode", "credentials.enc")
	if _, statErr := os.Stat(credentialsFile); statErr != nil {
		t.Fatalf("expected persisted credentials file for machine client flow, stat err=%v", statErr)
	}
}

func TestLoginCommand_NoKeyringWritesSecureFile(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("BARKNODE_ALLOW_STDIN_PASSPHRASE", "true")

	oldSet := keyringSet
	keyringSet = func(_, _, _ string) error {
		t.Fatalf("keyringSet must not be called when --no-keyring is set")
		return nil
	}
	t.Cleanup(func() { keyringSet = oldSet })

	setStdinLines(t, "test-passphrase")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/protocol/openid-connect/auth/device"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dev-code",
				"user_code":        "user-code",
				"verification_uri": "https://verify.example",
				"interval":         1,
			})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/protocol/openid-connect/token"):
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "access-xyz"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	oldCfg := appConfig
	appConfig = Config{KeycloakURL: server.URL, Realm: "barknode"}
	t.Cleanup(func() { appConfig = oldCfg })

	cmd := newLoginCommand()
	cmd.SetArgs([]string{"--no-keyring"})
	out := new(bytes.Buffer)
	cmd.SetOut(out)
	cmd.SetErr(out)

	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("login with --no-keyring failed: %v", err)
	}

	credentialsFile := filepath.Join(tmpHome, ".config", "barknode", "credentials.enc")
	info, err := os.Stat(credentialsFile)
	if err != nil {
		t.Fatalf("expected credentials file to be written: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("expected credentials file permission 0600, got %#o", got)
	}
}
