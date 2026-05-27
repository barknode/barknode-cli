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

func TestSSOShowRequiresOrgID(t *testing.T) {
	setupTestToken(t)
	setupConfigForServer(t, "https://example.invalid")

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"sso", "show"})
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "--org-id is required") {
		t.Fatalf("expected --org-id required error, got: %v", err)
	}
}

func TestSSOShow404ExitCode3(t *testing.T) {
	setupTestToken(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/orgs/org1/sso" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"sso", "--org-id", "org1", "show"})
	err := root.ExecuteContext(context.Background())
	if err == nil {
		t.Fatal("expected 404 error")
	}
	ae, ok := err.(*APIError)
	if !ok || ae.StatusCode != 404 {
		t.Fatalf("expected APIError 404, got: %v", err)
	}
}

func TestSSODisableConfirm(t *testing.T) {
	setupTestToken(t)
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete && r.URL.Path == "/api/v1/orgs/org1/sso" {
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
	root.SetArgs([]string{"sso", "--org-id", "org1", "disable"})
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "--yes required") {
		t.Fatalf("expected --yes required, got: %v", err)
	}

	root2 := NewRootCommand()
	root2.SetOut(new(bytes.Buffer))
	root2.SetErr(new(bytes.Buffer))
	root2.SetArgs([]string{"sso", "--org-id", "org1", "disable", "--yes"})
	if err := root2.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("disable with yes failed: %v", err)
	}
	if !called {
		t.Fatal("expected delete called")
	}
}

func TestSSOSet(t *testing.T) {
	setupTestToken(t)
	postCalled := false
	patchCalled := false
	mode := "missing"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/orgs/org1/sso" {
			if mode == "missing" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte("not found"))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"provider_type": "saml", "metadata_url": "https://m"})
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/api/v1/orgs/org1/sso" {
			postCalled = true
			_ = json.NewEncoder(w).Encode(map[string]any{"provider_type": "saml"})
			return
		}
		if r.Method == http.MethodPatch && r.URL.Path == "/api/v1/orgs/org1/sso" {
			patchCalled = true
			_ = json.NewEncoder(w).Encode(map[string]any{"provider_type": "saml"})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"sso", "--org-id", "org1", "set", "--provider-type", "saml", "--metadata-url", "https://m"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("sso set (post) failed: %v", err)
	}
	if !postCalled {
		t.Fatal("expected POST path for missing sso")
	}

	mode = "exists"
	root2 := NewRootCommand()
	root2.SetOut(new(bytes.Buffer))
	root2.SetErr(new(bytes.Buffer))
	root2.SetArgs([]string{"sso", "--org-id", "org1", "set", "--provider-type", "saml", "--metadata-url", "https://m2"})
	if err := root2.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("sso set (patch) failed: %v", err)
	}
	if !patchCalled {
		t.Fatal("expected PATCH path for existing sso")
	}
}
