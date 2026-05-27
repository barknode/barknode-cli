package cmd

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/hkdf"
	"golang.org/x/term"
)

const (
	keyringService    = "barknode"
	keyringUser       = "token"
	keyringRefresh    = "refresh_token"
	keyringRefreshExp = "refresh_token_exp"
)

var (
	keyringSet    = keyring.Set
	keyringGet    = keyring.Get
	keyringDelete = keyring.Delete
	readPassword  = term.ReadPassword
)

type storedToken struct {
	AccessToken            string            `json:"access_token"`
	RefreshToken           string            `json:"refresh_token,omitempty"`
	RefreshTokenExp        int64             `json:"refresh_token_exp,omitempty"`
	MachineClientSecrets   map[string]string `json:"machine_client_secrets,omitempty"`
	MachineClientTokens    map[string]string `json:"machine_client_tokens,omitempty"`
	MachineClientTokenExps map[string]int64  `json:"machine_client_token_exps,omitempty"`
}

type AuthMode int

const (
	AuthModeUnknown AuthMode = iota
	AuthModeDevice
	AuthModeMachineClient
)

type encryptedCredentials struct {
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

type inMemoryToken struct {
	token string
	exp   int64
}

var inMemoryCache = struct {
	sync.Mutex
	m map[string]inMemoryToken
}{m: make(map[string]inMemoryToken)}

func shouldUseEnvToken(tokenFromEnv bool) bool {
	if tokenFromEnv {
		return true
	}
	return strings.EqualFold(os.Getenv("CI"), "true") || strings.EqualFold(os.Getenv("GITHUB_ACTIONS"), "true")
}

func configDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "barknode"), nil
}

func readMachineSecret() ([]byte, error) {
	paths := []string{"/etc/machine-id", "/var/lib/dbus/machine-id"}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err == nil {
			v := strings.TrimSpace(string(b))
			if v != "" {
				return []byte(v), nil
			}
		}
	}
	return nil, fmt.Errorf("machine-id unavailable")
}

func saltPath() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "credentials.salt"), nil
}

func credentialsPath() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "credentials.enc"), nil
}

func ensureConfigDir() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func getOrCreateInstallSalt() ([]byte, error) {
	if _, err := ensureConfigDir(); err != nil {
		return nil, err
	}
	p, err := saltPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err == nil {
		if len(b) == 32 {
			return b, nil
		}
		return nil, fmt.Errorf("credentials.salt invalid length")
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	s := make([]byte, 32)
	if _, err := rand.Read(s); err != nil {
		return nil, err
	}
	if err := os.WriteFile(p, s, 0o600); err != nil {
		return nil, err
	}
	return s, nil
}

func deriveEncryptionKey(passphrase string) ([]byte, error) {
	machineSecret, err := readMachineSecret()
	if err != nil {
		return nil, err
	}
	installSalt, err := getOrCreateInstallSalt()
	if err != nil {
		return nil, err
	}

	uid := strconv.Itoa(os.Getuid())
	h := hkdf.New(sha256.New, machineSecret, installSalt, []byte("barknode-cli:"+uid))
	hkdfSalt := make([]byte, 32)
	if _, err := io.ReadFull(h, hkdfSalt); err != nil {
		return nil, err
	}

	return argon2.IDKey([]byte(passphrase), hkdfSalt, 3, 65536, 4, 32), nil
}

func promptPassphrase(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		allowedEnv := strings.EqualFold(strings.TrimSpace(os.Getenv("BARKNODE_ALLOW_STDIN_PASSPHRASE")), "true")
		if !allowStdinPassphrase && !allowedEnv {
			return "", fmt.Errorf("passphrase input requires interactive terminal; use --allow-stdin-passphrase or set BARKNODE_ALLOW_STDIN_PASSPHRASE=true to override")
		}
		fmt.Fprintln(os.Stderr, "WARNING: reading passphrase from non-interactive stdin")
		fmt.Fprint(os.Stderr, prompt)
		line, readErr := readLineFromStdin()
		fmt.Fprintln(os.Stderr)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return "", readErr
		}
		line = strings.TrimSpace(line)
		if line == "" {
			return "", fmt.Errorf("passphrase must not be empty")
		}
		return line, nil
	}

	fmt.Fprint(os.Stderr, prompt)
	b, err := readPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(b)) == "" {
		return "", fmt.Errorf("passphrase must not be empty")
	}
	return string(b), nil
}

func readLineFromStdin() (string, error) {
	buf := make([]byte, 0, 128)
	one := []byte{0}
	for {
		n, err := os.Stdin.Read(one)
		if n > 0 {
			if one[0] == '\n' {
				return string(buf), nil
			}
			buf = append(buf, one[0])
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return string(buf), io.EOF
			}
			return "", err
		}
	}
}

func saveStoredTokenEncrypted(st *storedToken, passphrase string) error {
	if strings.TrimSpace(passphrase) == "" {
		return fmt.Errorf("passphrase must not be empty")
	}
	if st == nil {
		st = &storedToken{}
	}

	if _, err := ensureConfigDir(); err != nil {
		return err
	}

	key, err := deriveEncryptionKey(passphrase)
	if err != nil {
		return err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}

	payload, err := json.Marshal(st)
	if err != nil {
		return err
	}
	ciphertext := gcm.Seal(nil, nonce, payload, nil)

	enc := encryptedCredentials{
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext),
	}
	out, err := json.Marshal(enc)
	if err != nil {
		return err
	}

	p, err := credentialsPath()
	if err != nil {
		return err
	}
	return os.WriteFile(p, out, 0o600)
}

func loadStoredTokenEncrypted(passphrase string) (*storedToken, error) {
	p, err := credentialsPath()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}

	var enc encryptedCredentials
	if err := json.Unmarshal(raw, &enc); err != nil {
		return nil, err
	}
	nonce, err := base64.StdEncoding.DecodeString(enc.Nonce)
	if err != nil {
		return nil, err
	}
	ciphertext, err := base64.StdEncoding.DecodeString(enc.Ciphertext)
	if err != nil {
		return nil, err
	}

	key, err := deriveEncryptionKey(passphrase)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, err
	}

	var st storedToken
	if err := json.Unmarshal(plaintext, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func saveTokenEncrypted(token, refreshToken string, refreshExpiresIn int64) error {
	p, err := credentialsPath()
	if err != nil {
		return err
	}

	var passphrase string
	var st *storedToken

	if _, statErr := os.Stat(p); errors.Is(statErr, os.ErrNotExist) {
		passphrase, err = promptPassphrase("Set passphrase for Barknode credentials: ")
		if err != nil {
			return err
		}
		st = &storedToken{}
	} else if statErr != nil {
		return statErr
	} else {
		passphrase, err = promptPassphrase("Enter passphrase for Barknode credentials: ")
		if err != nil {
			return err
		}
		st, err = loadStoredTokenEncrypted(passphrase)
		if err != nil {
			return err
		}
	}

	if st == nil {
		st = &storedToken{}
	}
	st.AccessToken = token
	if strings.TrimSpace(refreshToken) != "" {
		st.RefreshToken = refreshToken
		if refreshExpiresIn > 0 {
			st.RefreshTokenExp = time.Now().Unix() + refreshExpiresIn
		}
	}
	return saveStoredTokenEncrypted(st, passphrase)
}

func loadTokenEncrypted() (string, error) {
	passphrase, err := promptPassphrase("Enter passphrase for Barknode credentials: ")
	if err != nil {
		return "", err
	}
	st, err := loadStoredTokenEncrypted(passphrase)
	if err != nil {
		return "", err
	}
	if st.AccessToken == "" {
		return "", fmt.Errorf("stored token is empty")
	}
	return st.AccessToken, nil
}

func modifyStoredToken(modifier func(*storedToken) error) error {
	passphrase, err := promptPassphrase("Enter passphrase for Barknode credentials: ")
	if err != nil {
		return err
	}

	st, err := loadStoredTokenEncrypted(passphrase)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			setPassphrase, setErr := promptPassphrase("Set passphrase for Barknode credentials: ")
			if setErr != nil {
				return setErr
			}
			passphrase = setPassphrase
			st = &storedToken{}
		} else {
			return err
		}
	}

	if st == nil {
		st = &storedToken{}
	}
	if err := modifier(st); err != nil {
		return err
	}

	return saveStoredTokenEncrypted(st, passphrase)
}

func modifyStoredTokenIfExists(modifier func(*storedToken) error) error {
	passphrase, err := promptPassphrase("Enter passphrase for Barknode credentials: ")
	if err != nil {
		return err
	}

	st, err := loadStoredTokenEncrypted(passphrase)
	if err != nil {
		return err
	}
	if st == nil {
		st = &storedToken{}
	}
	if err := modifier(st); err != nil {
		return err
	}
	return saveStoredTokenEncrypted(st, passphrase)
}

func readStoredTokenForLookup() (*storedToken, error) {
	passphrase, err := promptPassphrase("Enter passphrase for Barknode credentials: ")
	if err != nil {
		return nil, err
	}
	return loadStoredTokenEncrypted(passphrase)
}

func StoreMachineClientSecret(clientID, secret string, noKeyring bool) error {
	_ = noKeyring
	if strings.TrimSpace(clientID) == "" {
		return fmt.Errorf("client_id is required")
	}
	if strings.TrimSpace(secret) == "" {
		return fmt.Errorf("client_secret is required")
	}

	return modifyStoredToken(func(st *storedToken) error {
		if st.MachineClientSecrets == nil {
			st.MachineClientSecrets = make(map[string]string)
		}
		st.MachineClientSecrets[clientID] = secret
		return nil
	})
}

func LoadMachineClientSecret(clientID string) (string, error) {
	if strings.TrimSpace(clientID) == "" {
		return "", fmt.Errorf("client_id is required")
	}

	st, err := readStoredTokenForLookup()
	if err != nil {
		return "", err
	}
	if st == nil || st.MachineClientSecrets == nil {
		return "", fmt.Errorf("machine client secret not found")
	}
	secret := st.MachineClientSecrets[clientID]
	if secret == "" {
		return "", fmt.Errorf("machine client secret not found")
	}
	return secret, nil
}

func StoreMachineClientToken(clientID, token string, exp int64, noKeyring bool) error {
	_ = noKeyring
	if strings.TrimSpace(clientID) == "" {
		return fmt.Errorf("client_id is required")
	}
	if strings.TrimSpace(token) == "" {
		return fmt.Errorf("token is required")
	}

	return modifyStoredToken(func(st *storedToken) error {
		if st.MachineClientTokens == nil {
			st.MachineClientTokens = make(map[string]string)
		}
		if st.MachineClientTokenExps == nil {
			st.MachineClientTokenExps = make(map[string]int64)
		}
		st.MachineClientTokens[clientID] = token
		st.MachineClientTokenExps[clientID] = exp
		return nil
	})
}

func LoadMachineClientToken(clientID string) (token string, exp int64, err error) {
	if strings.TrimSpace(clientID) == "" {
		return "", 0, fmt.Errorf("client_id is required")
	}

	st, err := readStoredTokenForLookup()
	if err != nil {
		return "", 0, err
	}
	if st == nil || st.MachineClientTokens == nil {
		return "", 0, fmt.Errorf("machine client token not found")
	}

	tok := st.MachineClientTokens[clientID]
	ex := int64(0)
	if st.MachineClientTokenExps != nil {
		ex = st.MachineClientTokenExps[clientID]
	}
	if tok == "" {
		return "", 0, fmt.Errorf("machine client token not found")
	}

	return tok, ex, nil
}

func storeAccessToken(token, refreshToken string, refreshExpiresIn int64, noKeyring bool) error {
	if strings.TrimSpace(token) == "" {
		return fmt.Errorf("token is required")
	}
	if !noKeyring {
		if err := keyringSet(keyringService, keyringUser, token); err == nil {
			if refreshToken != "" {
				exp := int64(0)
				if refreshExpiresIn > 0 {
					exp = time.Now().Unix() + refreshExpiresIn
				}
				_ = keyringSet(keyringService, keyringRefresh, refreshToken)
				_ = keyringSet(keyringService, keyringRefreshExp, strconv.FormatInt(exp, 10))
			}
			return nil
		}
		fmt.Fprintln(os.Stderr, "warning: OS keyring unavailable; falling back to encrypted file")
	}
	return saveTokenEncrypted(token, refreshToken, refreshExpiresIn)
}

func machineSecretAvailable(clientID string) bool {
	if strings.TrimSpace(clientID) == "" {
		return false
	}
	if strings.TrimSpace(os.Getenv("BARKNODE_CLIENT_SECRET")) != "" || strings.TrimSpace(os.Getenv("TF_VAR_client_secret")) != "" {
		return true
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) && !allowStdinPassphrase && !strings.EqualFold(strings.TrimSpace(os.Getenv("BARKNODE_ALLOW_STDIN_PASSPHRASE")), "true") {
		return false
	}
	secret, err := LoadMachineClientSecret(clientID)
	if err == nil && strings.TrimSpace(secret) != "" {
		return true
	}
	return false
}

func detectAuthMode() AuthMode {
	if appConfig.APIURL == "" && appConfig.KeycloakURL == "" {
		return AuthModeUnknown
	}
	if strings.TrimSpace(appConfig.ClientID) != "" {
		if machineSecretAvailable(strings.TrimSpace(appConfig.ClientID)) {
			return AuthModeMachineClient
		}
		if strings.TrimSpace(os.Getenv("BARKNODE_ACCESS_TOKEN")) != "" {
			return AuthModeDevice
		}
		if _, err := keyringGet(keyringService, keyringUser); err == nil {
			return AuthModeDevice
		}
		p, err := credentialsPath()
		if err == nil {
			if _, statErr := os.Stat(p); statErr == nil {
				return AuthModeDevice
			}
		}
		return AuthModeUnknown
	}
	if strings.TrimSpace(os.Getenv("BARKNODE_ACCESS_TOKEN")) != "" {
		return AuthModeDevice
	}
	if _, err := keyringGet(keyringService, keyringUser); err == nil {
		return AuthModeDevice
	}
	p, err := credentialsPath()
	if err == nil {
		if _, statErr := os.Stat(p); statErr == nil {
			return AuthModeDevice
		}
	}
	return AuthModeUnknown
}

func refreshDeviceToken(ctx context.Context, refreshToken string) (newAccess, newRefresh string, newRefreshExp int64, err error) {
	if strings.TrimSpace(refreshToken) == "" {
		return "", "", 0, fmt.Errorf("refresh token is required")
	}
	if appConfig.KeycloakURL == "" {
		return "", "", 0, fmt.Errorf("keycloak_url must be configured")
	}
	realm := appConfig.Realm
	if strings.TrimSpace(realm) == "" {
		realm = "barknode"
	}
	tokenURL := strings.TrimRight(appConfig.KeycloakURL, "/") + "/realms/" + realm + "/protocol/openid-connect/token"
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", "barknode-cli")
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if reqErr != nil {
		return "", "", 0, reqErr
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	hc := &http.Client{Timeout: 15 * time.Second}
	resp, doErr := hc.Do(req)
	if doErr != nil {
		return "", "", 0, doErr
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
		return "", "", 0, &APIError{StatusCode: 401, Body: "session expired; run barknode login to re-authenticate"}
	}
	if resp.StatusCode >= 300 {
		return "", "", 0, fmt.Errorf("refresh token exchange failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var tok struct {
		AccessToken      string `json:"access_token"`
		RefreshToken     string `json:"refresh_token"`
		RefreshExpiresIn int64  `json:"refresh_expires_in"`
	}
	if umErr := json.Unmarshal(body, &tok); umErr != nil {
		return "", "", 0, umErr
	}
	if strings.TrimSpace(tok.AccessToken) == "" {
		return "", "", 0, fmt.Errorf("refresh response missing access_token")
	}
	newExp := int64(0)
	if tok.RefreshToken != "" && tok.RefreshExpiresIn > 0 {
		newExp = time.Now().Unix() + tok.RefreshExpiresIn
	}
	return tok.AccessToken, tok.RefreshToken, newExp, nil
}

func loadRefreshTokenForDeviceFlow() (string, int64, error) {
	if rt, err := keyringGet(keyringService, keyringRefresh); err == nil && strings.TrimSpace(rt) != "" {
		exp := int64(0)
		if expRaw, expErr := keyringGet(keyringService, keyringRefreshExp); expErr == nil {
			if parsed, parseErr := strconv.ParseInt(strings.TrimSpace(expRaw), 10, 64); parseErr == nil {
				exp = parsed
			}
		}
		return rt, exp, nil
	}
	st, err := readStoredTokenForLookup()
	if err != nil {
		return "", 0, err
	}
	if st == nil || strings.TrimSpace(st.RefreshToken) == "" {
		return "", 0, fmt.Errorf("no refresh token found")
	}
	return st.RefreshToken, st.RefreshTokenExp, nil
}

func parseJWTClaims(token string) (exp int64, iss string, err error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, "", fmt.Errorf("invalid JWT format")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0, "", err
	}
	var claims struct {
		Exp int64  `json:"exp"`
		Iss string `json:"iss"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return 0, "", err
	}
	return claims.Exp, claims.Iss, nil
}

func resolveAccessToken(forceRefresh bool) (string, error) {
	if forceRefresh {
		if detectAuthMode() == AuthModeDevice {
			refreshToken, refreshTokenExp, err := loadRefreshTokenForDeviceFlow()
			if err == nil && strings.TrimSpace(refreshToken) != "" {
				now := time.Now().Unix()
				if refreshTokenExp == 0 || now <= refreshTokenExp {
					newAccess, newRefresh, newRefreshExp, refreshErr := refreshDeviceToken(context.Background(), refreshToken)
					if refreshErr != nil {
						return "", refreshErr
					}
					_ = keyringSet(keyringService, keyringUser, newAccess)
					if newRefresh != "" {
						_ = keyringSet(keyringService, keyringRefresh, newRefresh)
						_ = keyringSet(keyringService, keyringRefreshExp, strconv.FormatInt(newRefreshExp, 10))
					}
					_ = modifyStoredToken(func(next *storedToken) error {
						next.AccessToken = newAccess
						if newRefresh != "" {
							next.RefreshToken = newRefresh
							next.RefreshTokenExp = newRefreshExp
						}
						return nil
					})
					if err := keyringSet(keyringService, keyringUser, newAccess); err == nil {
						return newAccess, nil
					}
					return newAccess, nil
				}
			}
			return "", &APIError{StatusCode: 401, Body: "session expired; run barknode login to re-authenticate"}
		}

		clientID := strings.TrimSpace(appConfig.ClientID)
		if clientID == "" {
			return "", fmt.Errorf("client_id is required for forced token refresh")
		}

		clientSecret := os.Getenv("BARKNODE_CLIENT_SECRET")
		if clientSecret == "" {
			clientSecret = os.Getenv("TF_VAR_client_secret")
		}
		if clientSecret == "" {
			return "", &APIError{StatusCode: 401, Body: "machine client credentials incomplete: set BARKNODE_CLIENT_SECRET or TF_VAR_client_secret"}
		}

		token, err := clientCredentialsFlow(context.Background(), appConfig, clientID, clientSecret)
		if err != nil {
			return "", err
		}
		return token, nil
	}

	if envToken := strings.TrimSpace(os.Getenv("BARKNODE_ACCESS_TOKEN")); envToken != "" {
		exp, iss, err := parseJWTClaims(envToken)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: ignoring BARKNODE_ACCESS_TOKEN: %v\n", err)
		} else {
			now := time.Now().Unix()
			if exp > 0 && exp <= now {
				fmt.Fprintln(os.Stderr, "warning: BARKNODE_ACCESS_TOKEN is expired; falling back to stored credentials")
			} else if appConfig.KeycloakURL != "" && !strings.HasPrefix(iss, appConfig.KeycloakURL) {
				fmt.Fprintln(os.Stderr, "warning: BARKNODE_ACCESS_TOKEN issuer mismatch; falling back to stored credentials")
			} else {
				return envToken, nil
			}
		}
	}

	if clientID := strings.TrimSpace(appConfig.ClientID); clientID != "" {
		secretSource := ""
		clientSecret := strings.TrimSpace(os.Getenv("BARKNODE_CLIENT_SECRET"))
		if clientSecret != "" {
			secretSource = "env"
		} else {
			clientSecret = strings.TrimSpace(os.Getenv("TF_VAR_client_secret"))
			if clientSecret != "" {
				secretSource = "env"
			}
		}

		if clientSecret == "" {
			if storedSecret, err := LoadMachineClientSecret(clientID); err == nil && strings.TrimSpace(storedSecret) != "" {
				clientSecret = storedSecret
				secretSource = "encrypted_store"
			}
		}

		if clientSecret == "" {
			return "", &APIError{StatusCode: 401, Body: "machine client credentials incomplete: configure BARKNODE_CLIENT_SECRET or TF_VAR_client_secret, or run 'barknode login --client-id ... --client-secret ...'"}
		}

		now := time.Now().Unix()
		if secretSource == "env" {
			inMemoryCache.Lock()
			cached, ok := inMemoryCache.m[clientID]
			inMemoryCache.Unlock()
			if ok && cached.token != "" && cached.exp > now+60 {
				return cached.token, nil
			}
		} else {
			if cachedToken, exp, err := LoadMachineClientToken(clientID); err == nil && cachedToken != "" && exp > now+60 {
				return cachedToken, nil
			}
		}

		token, err := clientCredentialsFlow(context.Background(), appConfig, clientID, clientSecret)
		if err != nil {
			return "", err
		}
		exp, _, err := parseJWTClaims(token)
		if err != nil {
			exp = now + 300
		}

		if !quietMode {
			fmt.Fprintln(os.Stderr, "[auth] source: machine_client (fresh exchange)")
		}

		if secretSource == "env" {
			inMemoryCache.Lock()
			inMemoryCache.m[clientID] = inMemoryToken{token: token, exp: exp}
			inMemoryCache.Unlock()
		} else {
			_ = StoreMachineClientToken(clientID, token, exp, false)
		}

		return token, nil
	}

	if t, err := keyringGet(keyringService, keyringUser); err == nil && t != "" {
		exp, _, parseErr := parseJWTClaims(t)
		if parseErr != nil {
			return t, nil
		}
		if parseErr == nil && exp > time.Now().Unix()+60 {
			return t, nil
		}
		refreshToken, refreshTokenExp, loadErr := loadRefreshTokenForDeviceFlow()
		if loadErr == nil && strings.TrimSpace(refreshToken) != "" {
			now := time.Now().Unix()
			if refreshTokenExp == 0 || now <= refreshTokenExp {
				newAccess, newRefresh, newRefreshExp, refreshErr := refreshDeviceToken(context.Background(), refreshToken)
				if refreshErr == nil {
					_ = keyringSet(keyringService, keyringUser, newAccess)
					if newRefresh != "" {
						_ = keyringSet(keyringService, keyringRefresh, newRefresh)
						_ = keyringSet(keyringService, keyringRefreshExp, strconv.FormatInt(newRefreshExp, 10))
					}
					_ = modifyStoredToken(func(next *storedToken) error {
						next.AccessToken = newAccess
						if newRefresh != "" {
							next.RefreshToken = newRefresh
							next.RefreshTokenExp = newRefreshExp
						}
						return nil
					})
					if err := keyringSet(keyringService, keyringUser, newAccess); err == nil {
						return newAccess, nil
					}
					return newAccess, nil
				}
				if ae, ok := refreshErr.(*APIError); ok && ae.StatusCode == 401 {
					return "", refreshErr
				}
			}
		}
		return t, nil
	}

	if refreshToken, refreshTokenExp, err := loadRefreshTokenForDeviceFlow(); err == nil {
		if refreshToken != "" {
			now := time.Now().Unix()
			if refreshTokenExp == 0 || now <= refreshTokenExp {
				newAccess, newRefresh, newRefreshExp, refreshErr := refreshDeviceToken(context.Background(), refreshToken)
				if refreshErr == nil {
					_ = keyringSet(keyringService, keyringUser, newAccess)
					if newRefresh != "" {
						_ = keyringSet(keyringService, keyringRefresh, newRefresh)
						_ = keyringSet(keyringService, keyringRefreshExp, strconv.FormatInt(newRefreshExp, 10))
					}
					_ = modifyStoredToken(func(next *storedToken) error {
						next.AccessToken = newAccess
						if newRefresh != "" {
							next.RefreshToken = newRefresh
							next.RefreshTokenExp = newRefreshExp
						}
						return nil
					})
					if err := keyringSet(keyringService, keyringUser, newAccess); err == nil {
						return newAccess, nil
					}
					return newAccess, nil
				}
				if ae, ok := refreshErr.(*APIError); ok && ae.StatusCode == 401 {
					return "", refreshErr
				}
			}
		}
	}

	if t, err := loadTokenEncrypted(); err == nil {
		return t, nil
	}

	return "", fmt.Errorf("no stored token found; run barknode login")
}
