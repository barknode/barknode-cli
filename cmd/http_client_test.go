package cmd

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMachineClient401Refresh(t *testing.T) {
	t.Setenv("BARKNODE_ALLOW_STDIN_PASSPHRASE", "true")
	allowStdinPassphrase = true
	t.Cleanup(func() { allowStdinPassphrase = false })
	oldReadPassword := readPassword
	readPassword = func(_ int) ([]byte, error) { return []byte("passphrase"), nil }
	t.Cleanup(func() { readPassword = oldReadPassword })
	oldCfg := appConfig
	appConfig = Config{ClientID: "mc1", KeycloakURL: "", Realm: "barknode"}
	t.Cleanup(func() { appConfig = oldCfg })
	t.Setenv("BARKNODE_CLIENT_SECRET", "secret")
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	if err := saveStoredTokenEncrypted(&storedToken{MachineClientSecrets: map[string]string{"mc1": "stored-secret"}}, "passphrase"); err != nil {
		t.Fatalf("save stored token: %v", err)
	}

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.Contains(r.URL.Path, "/protocol/openid-connect/token") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"new-token"}`))
	}))
	defer tokenServer.Close()
	appConfig.KeycloakURL = tokenServer.URL

	var calls int
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		authz := r.Header.Get("Authorization")
		if calls == 1 {
			if authz != "Bearer old-token" {
				t.Fatalf("expected old token on first request, got %q", authz)
			}
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("unauthorized"))
			return
		}
		if authz != "Bearer new-token" {
			t.Fatalf("expected refreshed token on retry, got %q", authz)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer apiServer.Close()

	client, err := NewAPIClient(&Config{}, apiServer.URL, "old-token")
	if err != nil {
		t.Fatalf("NewAPIClient failed: %v", err)
	}
	client.mode = AuthModeMachineClient

	resp, err := client.Get(context.Background(), "/x")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	_ = resp.Body.Close()
	if calls != 2 {
		t.Fatalf("expected 2 calls (401 + retry), got %d", calls)
	}
}

func TestDeviceMode401NoRetry(t *testing.T) {
	serverCalls := 0
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serverCalls++
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("unauthorized"))
	}))
	defer apiServer.Close()

	client, err := NewAPIClient(&Config{}, apiServer.URL, "device-token")
	if err != nil {
		t.Fatalf("NewAPIClient failed: %v", err)
	}
	client.mode = AuthModeDevice

	_, err = client.Get(context.Background(), "/x")
	if err == nil {
		t.Fatal("expected error")
	}
	ae, ok := err.(*APIError)
	if !ok || ae.StatusCode != 401 || !strings.Contains(ae.Body, "session expired") {
		t.Fatalf("expected device session-expired APIError, got: %#v", err)
	}
	if serverCalls != 1 {
		t.Fatalf("expected single request without retry, got %d", serverCalls)
	}
}

func Test429RetryCount(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls <= 3 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("rate limited"))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client, err := NewAPIClient(&Config{}, server.URL, "token")
	if err != nil {
		t.Fatalf("NewAPIClient failed: %v", err)
	}

	resp, err := client.Get(context.Background(), "/x")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	_ = resp.Body.Close()
	if calls != 4 {
		t.Fatalf("expected 4 calls (3 retries + success), got %d", calls)
	}
}

func TestContextCancelDuringRetry(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("rate limited"))
	}))
	defer server.Close()

	client, err := NewAPIClient(&Config{}, server.URL, "token")
	if err != nil {
		t.Fatalf("NewAPIClient failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	_, err = client.Get(ctx, "/x")
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("expected fast cancellation, took %s", time.Since(start))
	}
}

func TestNon2xxErrorWrapping(t *testing.T) {
	statuses := []int{http.StatusBadRequest, http.StatusNotFound, http.StatusInternalServerError}
	for _, status := range statuses {
		t.Run(fmt.Sprintf("status_%d", status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte("boom"))
			}))
			defer server.Close()

			client, err := NewAPIClient(&Config{}, server.URL, "token")
			if err != nil {
				t.Fatalf("NewAPIClient failed: %v", err)
			}

			_, err = client.Get(context.Background(), "/x")
			if err == nil {
				t.Fatal("expected API error")
			}
			ae, ok := err.(*APIError)
			if !ok || ae.StatusCode != status {
				t.Fatalf("expected APIError status=%d, got %#v", status, err)
			}
		})
	}
}

func TestBuildHTTPClientCALoading(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	validPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})

	tmp := t.TempDir()
	caPath := filepath.Join(tmp, "ca.pem")
	if err := os.WriteFile(caPath, validPEM, 0o600); err != nil {
		t.Fatalf("write ca: %v", err)
	}
	_, err = buildHTTPClient(&Config{CAFile: caPath})
	if err != nil {
		t.Fatalf("expected valid CA load, got %v", err)
	}

	badPath := filepath.Join(tmp, "bad.pem")
	if err := os.WriteFile(badPath, []byte("not a pem"), 0o600); err != nil {
		t.Fatalf("write bad ca: %v", err)
	}
	_, err = buildHTTPClient(&Config{CAFile: badPath})
	if err == nil || !strings.Contains(err.Error(), "valid PEM") {
		t.Fatalf("expected invalid pem error, got %v", err)
	}
}

func TestHTTPSValidationAndInsecureGuard(t *testing.T) {
	if err := validateURLScheme("http://localhost:8080"); err != nil {
		t.Fatalf("localhost http should be allowed: %v", err)
	}
	if err := validateURLScheme("http://127.0.0.1:8080"); err != nil {
		t.Fatalf("loopback http should be allowed: %v", err)
	}
	if err := validateURLScheme("http://example.com"); err == nil {
		t.Fatal("non-localhost http should be rejected")
	}

	_, err := buildHTTPClient(&Config{InsecureSkipVerify: true})
	if err == nil || !strings.Contains(err.Error(), "BARKNODE_INSECURE_ACKNOWLEDGE_RISK") {
		t.Fatalf("expected insecure guard error, got %v", err)
	}
	t.Setenv("BARKNODE_INSECURE_ACKNOWLEDGE_RISK", "true")
	hc, err := buildHTTPClient(&Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatalf("expected insecure override to pass, got %v", err)
	}
	tr, _ := hc.Transport.(*http.Transport)
	if tr == nil || tr.TLSClientConfig == nil || !tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatalf("expected insecure transport config")
	}
	if tr.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("expected TLS min version 1.2")
	}
}
