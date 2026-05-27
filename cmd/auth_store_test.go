package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestGetOrCreateInstallSalt_CorruptFile(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("BARKNODE_ALLOW_STDIN_PASSPHRASE", "true")

	saltFile := filepath.Join(tmpHome, ".config", "barknode", "credentials.salt")
	if err := os.MkdirAll(filepath.Dir(saltFile), 0o700); err != nil {
		t.Fatalf("mkdir salt dir: %v", err)
	}
	original := []byte("short")
	if err := os.WriteFile(saltFile, original, 0o600); err != nil {
		t.Fatalf("write corrupt salt: %v", err)
	}

	_, err := getOrCreateInstallSalt()
	if err == nil {
		t.Fatalf("expected error for corrupt salt file")
	}
	if !strings.Contains(err.Error(), "invalid length") {
		t.Fatalf("expected invalid length error, got: %v", err)
	}

	current, readErr := os.ReadFile(saltFile)
	if readErr != nil {
		t.Fatalf("read salt after failure: %v", readErr)
	}
	if string(current) != string(original) {
		t.Fatalf("expected corrupt salt file to remain unchanged")
	}
}

func TestResolveAccessToken_KeyringFallthroughBothMissing(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("BARKNODE_ALLOW_STDIN_PASSPHRASE", "true")

	oldGet := keyringGet
	keyringGet = func(_, _ string) (string, error) { return "", keyring.ErrNotFound }
	t.Cleanup(func() { keyringGet = oldGet })

	_, err := resolveAccessToken(false)
	if err == nil {
		t.Fatalf("expected missing-token error")
	}
	if !strings.Contains(err.Error(), "no stored token found") {
		t.Fatalf("expected generic missing-token error, got: %v", err)
	}
	if strings.Contains(strings.ToLower(err.Error()), "keyring") {
		t.Fatalf("expected no keyring-specific error, got: %v", err)
	}
}

func TestNonTTYPassphraseFallback(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("BARKNODE_ALLOW_STDIN_PASSPHRASE", "true")

	oldReadPassword := readPassword
	readPassword = func(_ int) ([]byte, error) { return nil, syscall.ENOTTY }
	t.Cleanup(func() { readPassword = oldReadPassword })

	oldStdin := os.Stdin
	t.Cleanup(func() { os.Stdin = oldStdin })

	writePipeToStdin := func(t *testing.T, line string) {
		t.Helper()
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("create stdin pipe: %v", err)
		}
		if _, err := io.WriteString(w, line+"\n"); err != nil {
			t.Fatalf("write stdin pipe: %v", err)
		}
		if err := w.Close(); err != nil {
			t.Fatalf("close stdin writer: %v", err)
		}
		os.Stdin = r
		t.Cleanup(func() { _ = r.Close() })
	}

	writePipeToStdin(t, "fallback-passphrase")
	// TODO(security: P3-019): add assertions for encrypted-file fallback and salt-derivation behavior once spec is finalized.
	if err := saveTokenEncrypted("token-roundtrip", "", 0); err != nil {
		t.Fatalf("saveTokenEncrypted failed: %v", err)
	}

	writePipeToStdin(t, "fallback-passphrase")
	got, err := loadTokenEncrypted()
	if err != nil {
		t.Fatalf("loadTokenEncrypted failed: %v", err)
	}
	if got != "token-roundtrip" {
		t.Fatalf("expected roundtrip token token-roundtrip, got %q", got)
	}
}

func TestNonTTYPassphraseRefusedByDefault(t *testing.T) {
	t.Setenv("BARKNODE_ALLOW_STDIN_PASSPHRASE", "")
	allowStdinPassphrase = false
	oldStdin := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	if _, err := io.WriteString(w, "secret\n"); err != nil {
		t.Fatalf("write: %v", err)
	}
	_ = w.Close()
	os.Stdin = r
	t.Cleanup(func() {
		_ = r.Close()
		os.Stdin = oldStdin
	})
	_, err = promptPassphrase("Enter passphrase: ")
	if err == nil || !strings.Contains(err.Error(), "requires interactive terminal") {
		t.Fatalf("expected non-interactive refusal error, got: %v", err)
	}
}
