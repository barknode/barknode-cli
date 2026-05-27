package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMaintenanceWindowScopeColumn(t *testing.T) {
	setupTestToken(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "mw1", "name": "A", "start_at": "s", "end_at": "e", "check_id": ""},
			{"id": "mw2", "name": "B", "start_at": "s", "end_at": "e", "check_id": "chk1"},
		})
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"maintenance-window", "list", "--workspace", "ws1"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("maintenance-window list failed: %v", err)
	}
	if !strings.Contains(out.String(), "workspace") || !strings.Contains(out.String(), "check:chk1") {
		t.Fatalf("expected scope formatting, got: %s", out.String())
	}
}

func TestMaintenanceWindowDeleteConfirm(t *testing.T) {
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
	root.SetArgs([]string{"maintenance-window", "delete", "mw1", "--workspace", "ws1"})
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "--yes required") {
		t.Fatalf("expected --yes required, got: %v", err)
	}

	root2 := NewRootCommand()
	root2.SetOut(new(bytes.Buffer))
	root2.SetErr(new(bytes.Buffer))
	root2.SetArgs([]string{"maintenance-window", "delete", "mw1", "--workspace", "ws1", "--yes"})
	if err := root2.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("delete with yes failed: %v", err)
	}
	if !called {
		t.Fatal("expected delete endpoint called")
	}
}

func TestMaintenanceWindowCreate(t *testing.T) {
	setupTestToken(t)
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			called = true
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "mw1", "name": "Deploy"})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"maintenance-window", "create", "--workspace", "ws1", "--name", "Deploy", "--start-at", "2026-01-01T00:00:00Z", "--end-at", "2026-01-01T01:00:00Z"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if !called {
		t.Fatal("expected create endpoint called")
	}
}
