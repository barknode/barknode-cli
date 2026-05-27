package cmd

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	APIURL             string `yaml:"api_url"`
	Realm              string `yaml:"realm"`
	KeycloakURL        string `yaml:"keycloak_url"`
	ClientID           string `yaml:"client_id"`
	DefaultWorkspaceID string `yaml:"workspace_id"`
	CAFile             string `yaml:"ca_file"`
	InsecureSkipVerify bool   `yaml:"insecure_skip_verify"`
}

func defaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "barknode", "config.yaml"), nil
}

func LoadConfig(path string) (Config, error) {
	if path == "" {
		defaultPath, err := defaultConfigPath()
		if err != nil {
			return Config{}, err
		}
		path = defaultPath
	}

	cfg := Config{
		Realm: "barknode",
	}

	if raw, err := os.ReadFile(path); err == nil {
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return Config{}, fmt.Errorf("failed parsing config file %s: %w", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("failed reading config file %s: %w", path, err)
	}

	applyEnv := func(primary string, secondary string, target *string) {
		if v := os.Getenv(primary); v != "" {
			*target = v
			return
		}
		if secondary != "" {
			if v := os.Getenv(secondary); v != "" {
				*target = v
			}
		}
	}

	applyEnv("BARKNODE_API_URL", "TF_VAR_api_url", &cfg.APIURL)
	applyEnv("BARKNODE_CLIENT_ID", "TF_VAR_client_id", &cfg.ClientID)
	applyEnv("BARKNODE_KEYCLOAK_URL", "TF_VAR_keycloak_url", &cfg.KeycloakURL)
	applyEnv("BARKNODE_WORKSPACE_ID", "TF_VAR_workspace_id", &cfg.DefaultWorkspaceID)
	applyEnv("BARKNODE_REALM", "", &cfg.Realm)
	applyEnv("BARKNODE_CA_FILE", "", &cfg.CAFile)

	if v := strings.TrimSpace(os.Getenv("BARKNODE_INSECURE_SKIP_VERIFY")); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid BARKNODE_INSECURE_SKIP_VERIFY value %q: %w", v, err)
		}
		cfg.InsecureSkipVerify = parsed
	}

	if err := validateURLScheme(cfg.APIURL); err != nil {
		return Config{}, fmt.Errorf("invalid api_url: %w", err)
	}
	if err := validateURLScheme(cfg.KeycloakURL); err != nil {
		return Config{}, fmt.Errorf("invalid keycloak_url: %w", err)
	}

	return cfg, nil
}

func validateURLScheme(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("parse url: %w", err)
	}
	if u.Scheme == "https" {
		return nil
	}
	if u.Scheme != "http" {
		return fmt.Errorf("unsupported scheme %q; use https", u.Scheme)
	}
	hostname := strings.TrimSpace(u.Hostname())
	if hostname == "localhost" {
		return nil
	}
	ip := net.ParseIP(hostname)
	if ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("http is only allowed for localhost/loopback")
}

func SaveConfig(cfg Config, path string) error {
	if path == "" {
		defaultPath, err := defaultConfigPath()
		if err != nil {
			return err
		}
		path = defaultPath
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("failed creating config directory for %s: %w", path, err)
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed marshaling config: %w", err)
	}

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("failed writing config file %s: %w", path, err)
	}

	return nil
}
