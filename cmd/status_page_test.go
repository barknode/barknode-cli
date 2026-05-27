package cmd

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStatusPage404ExitCode3(t *testing.T) {
	setupTestToken(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	root.SetArgs([]string{"status-page", "show", "--workspace", "ws1"})
	err := root.ExecuteContext(context.Background())
	if err == nil {
		t.Fatal("expected 404 error")
	}
	ae, ok := err.(*APIError)
	if !ok || ae.StatusCode != 404 {
		t.Fatalf("expected APIError 404, got: %v", err)
	}
}

func TestStatusPageConfigure409Guidance(t *testing.T) {
	setupTestToken(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte("already exists"))
	}))
	defer server.Close()
	setupConfigForServer(t, server.URL)

	root := NewRootCommand()
	stdout := new(bytes.Buffer)
	stderr := new(bytes.Buffer)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs([]string{"status-page", "configure", "--workspace", "ws1", "--name", "Prod", "--slug", "prod"})
	err := root.ExecuteContext(context.Background())
	if err == nil {
		t.Fatal("expected 409 error")
	}
	if !strings.Contains(stderr.String(), "Use 'barknode status-page update'") {
		t.Fatalf("expected guidance message on stderr, got: %s", stderr.String())
	}
}

func TestStatusPageRemoveConfirm(t *testing.T) {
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
	root.SetArgs([]string{"status-page", "remove", "--workspace", "ws1"})
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "--yes required") {
		t.Fatalf("expected --yes required, got: %v", err)
	}

	root2 := NewRootCommand()
	root2.SetOut(new(bytes.Buffer))
	root2.SetErr(new(bytes.Buffer))
	root2.SetArgs([]string{"status-page", "remove", "--workspace", "ws1", "--yes"})
	if err := root2.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("remove with yes failed: %v", err)
	}
	if !called {
		t.Fatal("expected delete to be called")
	}
}
