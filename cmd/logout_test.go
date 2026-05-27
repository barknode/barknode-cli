package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestLogoutClearsCredentials(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("BARKNODE_ALLOW_STDIN_PASSPHRASE", "true")

	oldConfigFile := configFile
	oldAppConfig := appConfig
	configFile = filepath.Join(tmp, "config.yaml")
	appConfig = Config{ClientID: "mc_123", APIURL: "https://api.example"}
	t.Cleanup(func() {
		configFile = oldConfigFile
		appConfig = oldAppConfig
	})

	if err := SaveConfig(appConfig, configFile); err != nil {
		t.Fatalf("save config: %v", err)
	}

	credPath, err := credentialsPath()
	if err != nil {
		t.Fatalf("credentialsPath: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(credPath), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(credPath, []byte("{}"), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}
	oldReadPassword := readPassword
	readPassword = func(_ int) ([]byte, error) { return []byte("passphrase"), nil }
	t.Cleanup(func() { readPassword = oldReadPassword })
	if err := saveStoredTokenEncrypted(&storedToken{RefreshToken: "refresh-1", RefreshTokenExp: 9999999999}, "passphrase"); err != nil {
		t.Fatalf("save encrypted token: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/protocol/openid-connect/revoke") {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	appConfig.KeycloakURL = server.URL
	appConfig.Realm = "barknode"

	oldKeyringDelete := keyringDelete
	keyringDelete = func(_, _ string) error { return nil }
	t.Cleanup(func() { keyringDelete = oldKeyringDelete })

	cmd := newLogoutCommand()
	out := new(bytes.Buffer)
	cmd.SetOut(out)
	cmd.SetErr(out)
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("logout failed: %v", err)
	}

	if _, statErr := os.Stat(credPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected credentials.enc removed, stat err=%v", statErr)
	}

	cfg, err := LoadConfig(configFile)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.ClientID != "" {
		t.Fatalf("expected client_id cleared, got %q", cfg.ClientID)
	}
}

func TestLogoutIdempotent(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("BARKNODE_ALLOW_STDIN_PASSPHRASE", "true")

	oldConfigFile := configFile
	oldAppConfig := appConfig
	configFile = filepath.Join(tmp, "config.yaml")
	appConfig = Config{}
	t.Cleanup(func() {
		configFile = oldConfigFile
		appConfig = oldAppConfig
	})

	oldKeyringDelete := keyringDelete
	keyringDelete = func(_, _ string) error { return keyring.ErrNotFound }
	t.Cleanup(func() { keyringDelete = oldKeyringDelete })

	cmd := newLogoutCommand()
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("logout should be idempotent, got: %v", err)
	}
}

func TestLogoutFailsWhenBothStoresFail(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)

	oldConfigFile := configFile
	oldAppConfig := appConfig
	configFile = filepath.Join(tmp, "config.yaml")
	appConfig = Config{}
	t.Cleanup(func() {
		configFile = oldConfigFile
		appConfig = oldAppConfig
	})

	oldKeyringDelete := keyringDelete
	keyringDelete = func(_, _ string) error { return fmt.Errorf("boom") }
	t.Cleanup(func() { keyringDelete = oldKeyringDelete })

	blockedDir := filepath.Join(tmp, ".config")
	if err := os.MkdirAll(blockedDir, 0o700); err != nil {
		t.Fatalf("mkdir blocked dir: %v", err)
	}
	if err := os.Chmod(blockedDir, 0o000); err != nil {
		t.Fatalf("chmod blocked dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(blockedDir, 0o700) })

	cmd := newLogoutCommand()
	err := cmd.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "logout failed") {
		t.Fatalf("expected logout failure, got: %v", err)
	}
}

func TestRevokeRefreshToken(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.Contains(r.URL.Path, "/protocol/openid-connect/revoke") {
			http.NotFound(w, r)
			return
		}
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	err := revokeRefreshToken(context.Background(), Config{KeycloakURL: server.URL, Realm: "barknode", ClientID: "barknode-cli"}, "rt-1")
	if err != nil {
		t.Fatalf("revokeRefreshToken failed: %v", err)
	}
	if !called {
		t.Fatal("expected revoke endpoint call")
	}
}
