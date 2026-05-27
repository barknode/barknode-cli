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

func TestIntegrationList(t *testing.T) {
	setupTestToken(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/workspaces/ws1/integrations" {
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "int1", "provider_type": "slack", "enabled": true}})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"integration", "list", "--workspace", "ws1"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("integration list failed: %v", err)
	}
	if !strings.Contains(out.String(), "int1") {
		t.Fatalf("expected int1 in output: %s", out.String())
	}
}

func TestIntegrationCreate(t *testing.T) {
	setupTestToken(t)
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/v1/workspaces/ws1/integrations" {
			b, _ := io.ReadAll(r.Body)
			body = string(b)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "int1", "provider_type": "slack"})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"integration", "create", "--workspace", "ws1", "--provider-type", "slack", "--config-json", `{"default_channel":"#ops"}`})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("integration create failed: %v", err)
	}
	if !strings.Contains(body, "provider_type") || !strings.Contains(body, "config") {
		t.Fatalf("unexpected payload: %s", body)
	}
}

func TestIntegrationGetMissClientSide(t *testing.T) {
	setupTestToken(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "intX", "provider_type": "slack", "enabled": true}})
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"integration", "get", "int1", "--workspace", "ws1"})
	err := root.ExecuteContext(context.Background())
	if err == nil {
		t.Fatal("expected not found error")
	}
	ae, ok := err.(*APIError)
	if !ok || ae.StatusCode != 404 {
		t.Fatalf("expected APIError 404, got: %v", err)
	}
}

func TestIntegrationDeleteConfirm(t *testing.T) {
	setupTestToken(t)
	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"integration", "delete", "int1", "--workspace", "ws1"})
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "--yes required") {
		t.Fatalf("expected --yes required, got: %v", err)
	}
}

func TestAccountIntegrationList(t *testing.T) {
	setupTestToken(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/account/integrations" {
			_ = json.NewEncoder(w).Encode([]map[string]any{{"provider_type": "slack", "enabled": true}})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	out := new(bytes.Buffer)
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"account-integration", "list"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("account integration list failed: %v", err)
	}
	if !strings.Contains(out.String(), "slack") {
		t.Fatalf("expected slack in output: %s", out.String())
	}
}

func TestAccountIntegrationConfigure(t *testing.T) {
	setupTestToken(t)
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && r.URL.Path == "/api/v1/account/integrations/slack" {
			called = true
			_ = json.NewEncoder(w).Encode(map[string]any{"provider_type": "slack", "enabled": true})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"account-integration", "configure", "--provider-type", "slack", "--config-json", `{"default_channel":"#ops"}`})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("account integration configure failed: %v", err)
	}
	if !called {
		t.Fatal("expected PUT to be called")
	}
}
