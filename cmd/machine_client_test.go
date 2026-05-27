package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestMachineClientList(t *testing.T) {
	setupTestToken(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/machine-clients" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "mc1", "name": "bot", "scope_type": "account", "workspace_id": ""}})
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"machine-client", "list"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("machine-client list failed: %v", err)
	}
	if !strings.Contains(out.String(), "mc1") {
		t.Fatalf("expected mc1 in output, got: %s", out.String())
	}
}

func TestMachineClientCreate(t *testing.T) {
	setupTestToken(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/machine-clients" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "mc1", "name": "bot", "client_secret": "top-secret"})
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	stdout := new(bytes.Buffer)
	stderr := new(bytes.Buffer)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs([]string{"machine-client", "create", "--name", "bot", "--scope-type", "account"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("machine-client create failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "Created machine client") {
		t.Fatalf("expected summary in stdout, got: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), "top-secret") {
		t.Fatalf("secret leaked to stdout: %s", stdout.String())
	}
}

func TestMachineClientSecretNotOnStdout(t *testing.T) {
	setupTestToken(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "mc1", "name": "bot", "client_secret": "only-stderr"})
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	stdout := new(bytes.Buffer)
	stderr := new(bytes.Buffer)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs([]string{"machine-client", "create", "--name", "bot", "--scope-type", "account"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("machine-client create failed: %v", err)
	}
	if strings.Contains(stdout.String(), "only-stderr") {
		t.Fatalf("secret leaked to stdout")
	}
}

func TestMachineClientDeleteConfirm(t *testing.T) {
	setupTestToken(t)
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			called = true
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"machine-client", "delete", "mc1"})
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "--yes required") {
		t.Fatalf("expected --yes error, got: %v", err)
	}

	root2 := NewRootCommand()
	root2.SetOut(new(bytes.Buffer))
	root2.SetErr(new(bytes.Buffer))
	root2.SetArgs([]string{"machine-client", "delete", "mc1", "--yes"})
	if err := root2.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("delete with yes failed: %v", err)
	}
	if !called {
		t.Fatal("expected delete endpoint to be called")
	}
}

func TestMachineClientRotateSecretConfirm(t *testing.T) {
	setupTestToken(t)
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/rotate-secret") && r.Method == http.MethodPost {
			called = true
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "other", "client_secret": "rotated"})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"machine-client", "rotate-secret", "mc1"})
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "--yes required") {
		t.Fatalf("expected --yes error, got: %v", err)
	}

	root2 := NewRootCommand()
	root2.SetOut(new(bytes.Buffer))
	root2.SetErr(new(bytes.Buffer))
	root2.SetArgs([]string{"machine-client", "rotate-secret", "mc1", "--yes"})
	if err := root2.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("rotate with yes failed: %v", err)
	}
	if !called {
		t.Fatal("expected rotate endpoint to be called")
	}
}

func TestMachineClientCreateWorkspaceFlag(t *testing.T) {
	setupTestToken(t)
	var lastBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		lastBody = string(b)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "mc1", "name": "bot", "client_secret": "abc"})
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"machine-client", "create", "--name", "bot", "--scope-type", "workspace", "--workspace", "ws1"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("create workspace scope failed: %v", err)
	}
	if !strings.Contains(lastBody, "workspace_id") {
		t.Fatalf("expected workspace_id in payload, got: %s", lastBody)
	}

	root2 := NewRootCommand()
	root2.SetOut(new(bytes.Buffer))
	root2.SetErr(new(bytes.Buffer))
	root2.SetArgs([]string{"machine-client", "create", "--name", "bot", "--scope-type", "account"})
	if err := root2.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("create account scope failed: %v", err)
	}
	if strings.Contains(lastBody, "workspace_id") {
		t.Fatalf("did not expect workspace_id for account scope payload: %s", lastBody)
	}

	_ = os.Stdin
}
