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

func setupTestToken(t *testing.T) {
	t.Helper()
	oldGet := keyringGet
	keyringGet = func(_, _ string) (string, error) { return "test-token", nil }
	t.Cleanup(func() { keyringGet = oldGet })
}

func setupConfigForServer(t *testing.T, serverURL string) {
	t.Helper()
	t.Setenv("BARKNODE_API_URL", serverURL)
	appConfig = Config{APIURL: serverURL, Realm: "barknode"}
}

func TestWorkspaceListCommand(t *testing.T) {
	setupTestToken(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/workspaces" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "ws_1", "name": "Dev", "slug": "dev"}})
	}))
	defer server.Close()

	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"workspace", "list"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("workspace list failed: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "Dev") {
		t.Fatalf("expected workspace list output to contain Dev, got: %s", output)
	}
}

func TestCheckListCommand(t *testing.T) {
	setupTestToken(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/workspaces/ws_1/checks" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "chk_1", "name": "API", "interval_seconds": 60, "paused": false}})
	}))
	defer server.Close()

	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"check", "list", "--workspace", "ws_1"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("check list failed: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "API") {
		t.Fatalf("expected check list output to contain API, got: %s", output)
	}
}

func TestCheckPingCommand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/p/token123" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"check", "ping", "token123"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("check ping failed: %v", err)
	}

	if !strings.Contains(out.String(), "Ping accepted") {
		t.Fatalf("expected ping success output, got: %s", out.String())
	}
}

func TestLoadConfigDefaultsAndEnvOverride(t *testing.T) {
	tmp := t.TempDir()
	configPath := filepath.Join(tmp, "config.yaml")
	if err := os.WriteFile(configPath, []byte("api_url: https://from-file\nrealm: barknode\nkeycloak_url: https://kc\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("BARKNODE_API_URL", "https://from-env")
	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.APIURL != "https://from-env" {
		t.Fatalf("expected env override api_url, got %s", cfg.APIURL)
	}
	if cfg.Realm != "barknode" {
		t.Fatalf("expected realm barknode, got %s", cfg.Realm)
	}
}

func TestWorkspaceCreateCommand(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	setupTestToken(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/workspaces" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "Platform") {
			http.Error(w, "unexpected payload", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "ws_new", "name": "Platform"})
	}))
	defer server.Close()

	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"workspace", "create", "--name", "Platform"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("workspace create failed: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "Platform") && !strings.Contains(output, "ws_new") {
		t.Fatalf("expected workspace create output to contain name or id, got: %s", output)
	}
}

func TestWorkspaceSwitchCommand(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	t.Skip("workspace switch/use/select command is not implemented in current CLI")
}

func TestCheckCreateCommand(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	setupTestToken(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/workspaces/ws_1/checks" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "chk_1", "name": "API", "interval_seconds": 60})
	}))
	defer server.Close()

	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"check", "create", "--workspace", "ws_1", "--name", "API", "--interval", "60"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("check create failed: %v", err)
	}

	if got := out.String(); !strings.Contains(got, "chk_1") && !strings.Contains(got, "API") {
		t.Fatalf("expected check create output to contain id or name, got: %s", got)
	}
}

func TestCheckPauseCommand(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	setupTestToken(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/workspaces/ws_1/checks/chk_1" || r.Method != http.MethodPatch {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "\"paused\":true") {
			http.Error(w, "expected paused=true payload", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"check", "pause", "chk_1", "--workspace", "ws_1"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("check pause failed: %v", err)
	}

	if got := out.String(); !strings.Contains(got, "updated paused=true") {
		t.Fatalf("expected pause output, got: %s", got)
	}
}

func TestCheckResumeCommand(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	setupTestToken(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/workspaces/ws_1/checks/chk_1" || r.Method != http.MethodPatch {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "\"paused\":false") {
			http.Error(w, "expected paused=false payload", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"check", "resume", "chk_1", "--workspace", "ws_1"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("check resume failed: %v", err)
	}

	if got := out.String(); !strings.Contains(got, "updated paused=false") {
		t.Fatalf("expected resume output, got: %s", got)
	}
}
