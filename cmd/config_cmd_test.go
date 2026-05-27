package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigShowDoesNotLeakSecret(t *testing.T) {
	tmp := t.TempDir()
	configPath := filepath.Join(tmp, "config.yaml")

	oldConfigFile := configFile
	oldAppConfig := appConfig
	configFile = configPath
	appConfig = Config{ClientID: "mc_123", APIURL: "https://api.example"}
	t.Cleanup(func() {
		configFile = oldConfigFile
		appConfig = oldAppConfig
	})

	cmd := newConfigShowCommand()
	out := new(bytes.Buffer)
	cmd.SetOut(out)
	cmd.SetErr(out)

	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("config show failed: %v", err)
	}

	got := out.String()
	if !strings.Contains(got, "[stored in credentials.enc]") {
		t.Fatalf("expected redacted client secret marker, got: %s", got)
	}
	if strings.Contains(got, "svc-secret") {
		t.Fatalf("secret leaked in output: %s", got)
	}
}

func TestConfigSetClientSecretBlocked(t *testing.T) {
	cmd := newConfigSetCommand()
	cmd.SetArgs([]string{"client_secret", "foo"})
	err := cmd.ExecuteContext(context.Background())
	if err == nil {
		t.Fatal("expected error when setting client_secret")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "login") {
		t.Fatalf("expected login hint in error, got: %v", err)
	}
}

func TestConfigGetSet(t *testing.T) {
	tmp := t.TempDir()
	configPath := filepath.Join(tmp, "config.yaml")

	oldConfigFile := configFile
	oldAppConfig := appConfig
	configFile = configPath
	appConfig = Config{Realm: "barknode"}
	t.Cleanup(func() {
		configFile = oldConfigFile
		appConfig = oldAppConfig
	})

	setCmd := newConfigSetCommand()
	setCmd.SetArgs([]string{"api_url", "http://test"})
	if err := setCmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("config set failed: %v", err)
	}

	getCmd := newConfigGetCommand()
	out := new(bytes.Buffer)
	getCmd.SetOut(out)
	getCmd.SetErr(out)
	getCmd.SetArgs([]string{"api_url"})
	if err := getCmd.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("config get failed: %v", err)
	}

	if strings.TrimSpace(out.String()) != "http://test" {
		t.Fatalf("expected http://test, got %q", out.String())
	}
}

func TestSaveConfigNoClientSecret(t *testing.T) {
	tmp := t.TempDir()
	configPath := filepath.Join(tmp, "config.yaml")

	cfg := Config{
		APIURL:             "https://api.example",
		KeycloakURL:        "https://kc.example",
		Realm:              "barknode",
		ClientID:           "mc_123",
		DefaultWorkspaceID: "ws_1",
	}

	if err := SaveConfig(cfg, configPath); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config failed: %v", err)
	}
	if strings.Contains(string(raw), "client_secret") {
		t.Fatalf("config should not contain client_secret key, got:\n%s", string(raw))
	}
}

func TestSaveConfigFileMode0600(t *testing.T) {
	tmp := t.TempDir()
	configPath := filepath.Join(tmp, "config.yaml")

	if err := SaveConfig(Config{APIURL: "https://api.example"}, configPath); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	info, err := os.Stat(configPath)
	if err != nil {
		t.Fatalf("stat config failed: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("expected mode 0600, got %#o", got)
	}
}
