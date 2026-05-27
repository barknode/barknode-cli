package cmd

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type APIClient struct {
	apiURL     string
	httpClient *http.Client
	token      string
	mode       AuthMode
}

func NewAPIClient(cfg *Config, apiURL, token string) (*APIClient, error) {
	hc, err := buildHTTPClient(cfg)
	if err != nil {
		return nil, err
	}
	return &APIClient{
		apiURL:     strings.TrimRight(apiURL, "/"),
		token:      token,
		httpClient: hc,
		mode:       detectAuthMode(),
	}, nil
}

func buildHTTPClient(cfg *Config) (*http.Client, error) {
	transport := &http.Transport{}
	if cfg == nil {
		return &http.Client{Timeout: 15 * time.Second, Transport: transport}, nil
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if strings.TrimSpace(cfg.CAFile) != "" {
		pemBytes, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("failed reading CA file %s: %w", cfg.CAFile, err)
		}
		if len(pemBytes) == 0 {
			return nil, fmt.Errorf("CA file %s is empty", cfg.CAFile)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, fmt.Errorf("CA file %s does not contain valid PEM certificates", cfg.CAFile)
		}
		tlsConfig.RootCAs = pool
	}
	if cfg.InsecureSkipVerify {
		if os.Getenv("BARKNODE_INSECURE_ACKNOWLEDGE_RISK") != "true" {
			return nil, fmt.Errorf("insecure_skip_verify requires BARKNODE_INSECURE_ACKNOWLEDGE_RISK=true")
		}
		fmt.Fprintln(os.Stderr, "WARNING: TLS certificate verification disabled by insecure_skip_verify")
		tlsConfig.InsecureSkipVerify = true
	}
	transport.TLSClientConfig = tlsConfig
	return &http.Client{Timeout: 15 * time.Second, Transport: transport}, nil
}

func (c *APIClient) do(ctx context.Context, method, path string, body interface{}, auth bool) (*http.Response, error) {
	var payload []byte
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = encoded
	}

	makeReq := func() (*http.Request, error) {
		var reqBody *bytes.Reader
		if payload != nil {
			reqBody = bytes.NewReader(payload)
		} else {
			reqBody = bytes.NewReader(nil)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.apiURL+path, reqBody)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if auth {
			if c.token == "" {
				return nil, fmt.Errorf("missing access token; run barknode login or set BARKNODE_ACCESS_TOKEN")
			}
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		return req, nil
	}

	attempt429 := 0
	refreshed401 := false

	for {
		req, err := makeReq()
		if err != nil {
			return nil, err
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp, nil
		}

		if resp.StatusCode == http.StatusUnauthorized && auth {
			_ = resp.Body.Close()
			if c.mode == AuthModeDevice {
				return nil, &APIError{StatusCode: 401, Body: "session expired; run barknode login to re-authenticate"}
			}
			if refreshed401 {
				return nil, &APIError{StatusCode: 401, Body: "unauthorized"}
			}
			if c.mode != AuthModeMachineClient {
				return nil, &APIError{StatusCode: 401, Body: "unauthorized"}
			}
			newToken, refreshErr := resolveAccessToken(true)
			if refreshErr != nil {
				return nil, refreshErr
			}
			c.token = newToken
			refreshed401 = true
			continue
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			if attempt429 >= 3 {
				_ = resp.Body.Close()
				return nil, &APIError{StatusCode: 429, Body: "rate limit exceeded"}
			}
			retryAfter := 5 * time.Second
			if h := strings.TrimSpace(resp.Header.Get("Retry-After")); h != "" {
				if parsedAt, parseErr := http.ParseTime(h); parseErr == nil {
					delta := time.Until(parsedAt)
					if delta > 0 {
						retryAfter = delta
					}
				} else if sec, atoiErr := strconv.Atoi(h); atoiErr == nil && sec > 0 {
					retryAfter = time.Duration(sec) * time.Second
				}
			}
			if retryAfter > 300*time.Second {
				retryAfter = 300 * time.Second
			}
			_ = resp.Body.Close()
			attempt429++
			select {
			case <-time.After(retryAfter):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			continue
		}

		err = WrapAPIResponse(resp)
		_ = resp.Body.Close()
		return nil, err
	}
}

func (c *APIClient) Get(ctx context.Context, path string) (*http.Response, error) {
	return c.do(ctx, http.MethodGet, path, nil, true)
}

func (c *APIClient) Post(ctx context.Context, path string, body interface{}) (*http.Response, error) {
	return c.do(ctx, http.MethodPost, path, body, true)
}

func (c *APIClient) Put(ctx context.Context, path string, body interface{}) (*http.Response, error) {
	return c.do(ctx, http.MethodPut, path, body, true)
}

func (c *APIClient) Patch(ctx context.Context, path string, body interface{}) (*http.Response, error) {
	return c.do(ctx, http.MethodPatch, path, body, true)
}

func (c *APIClient) Delete(ctx context.Context, path string) (*http.Response, error) {
	return c.do(ctx, http.MethodDelete, path, nil, true)
}

func (c *APIClient) PostNoAuth(ctx context.Context, path string, body interface{}) (*http.Response, error) {
	return c.do(ctx, http.MethodPost, path, body, false)
}
