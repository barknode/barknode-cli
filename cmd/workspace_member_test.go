package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkspaceMemberList(t *testing.T) {
	setupTestToken(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/workspaces/ws1/members" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"account_id": "acc1", "role": "owner", "joined_at": "2026-01-01T00:00:00Z"}})
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"workspace", "member", "list", "--workspace", "ws1"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("workspace member list failed: %v", err)
	}
	if !strings.Contains(out.String(), "acc1") {
		t.Fatalf("expected acc1 in output, got: %s", out.String())
	}
}

func TestWorkspaceMemberAdd(t *testing.T) {
	setupTestToken(t)
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"workspace", "member", "add", "--workspace", "ws1", "--account-id", "acc123"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("workspace member add failed: %v", err)
	}
	if !strings.Contains(body, "account_id") || !strings.Contains(body, "acc123") {
		t.Fatalf("expected account_id payload, got: %s", body)
	}
}

func TestWorkspaceMemberRemoveConfirm(t *testing.T) {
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
	root.SetArgs([]string{"workspace", "member", "remove", "acc1", "--workspace", "ws1"})
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "--yes required") {
		t.Fatalf("expected --yes required error, got: %v", err)
	}

	root2 := NewRootCommand()
	root2.SetOut(new(bytes.Buffer))
	root2.SetErr(new(bytes.Buffer))
	root2.SetArgs([]string{"workspace", "member", "remove", "acc1", "--workspace", "ws1", "--yes"})
	if err := root2.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("remove with yes failed: %v", err)
	}
	if !called {
		t.Fatal("expected delete call")
	}
}

func TestWorkspaceInvite(t *testing.T) {
	setupTestToken(t)
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"workspace", "invite", "--workspace", "ws1", "--email", "a@b.com"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("invite failed: %v", err)
	}
	if !strings.Contains(body, "email") || !strings.Contains(body, "a@b.com") {
		t.Fatalf("expected email payload, got: %s", body)
	}
}

func TestInviteNoListOrRevoke(t *testing.T) {
	setupTestToken(t)
	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"workspace", "invite", "list"})
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "unknown") {
		t.Fatalf("expected unknown subcommand error, got: %v", err)
	}
}
