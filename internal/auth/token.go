package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/VictorHeDev/oura-health/internal/ourahttp"
	"github.com/VictorHeDev/oura-health/internal/version"
)

const tokenURL = "https://api.ouraring.com/oauth/token"
const maxExpirySeconds = math.MaxInt64 / int64(time.Second)

// Tokens mirrors the JSON that Oura returns from the token endpoint.
// obtainedAt is unexported so it is never written back into the file; it is
// derived from the file's mtime on load and set to now after a refresh.
type Tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope,omitempty"`
	IDToken      string `json:"id_token,omitempty"`

	obtainedAt time.Time
}

func Load(path string) (*Tokens, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", path, err)
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	var tokens Tokens
	if err := json.Unmarshal(data, &tokens); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	tokens.obtainedAt = info.ModTime()
	return &tokens, nil
}

func (t *Tokens) Save(path string) error {
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return fmt.Errorf("encode tokens: %w", err)
	}
	data = append(data, '\n')

	file, err := os.CreateTemp(filepath.Dir(path), ".oura-token-*")
	if err != nil {
		return fmt.Errorf("create temporary token file: %w", err)
	}
	defer os.Remove(file.Name())
	defer file.Close()

	if _, err := file.Write(data); err != nil {
		return fmt.Errorf("write temporary token file: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync temporary token file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close temporary token file: %w", err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("replace token file: %w", err)
	}
	return nil
}

// Expired leaves a one minute margin so a token does not expire mid-request.
func (t *Tokens) Expired() bool {
	if strings.TrimSpace(t.AccessToken) == "" || !validExpiry(t.ExpiresIn) {
		return true
	}
	return time.Now().After(t.obtainedAt.Add(time.Duration(t.ExpiresIn)*time.Second - time.Minute))
}

// Refresh exchanges the refresh token for a new token pair. Oura rotates
// refresh tokens, so the receiver is mutated and the caller must Save it.
func (t *Tokens) Refresh(ctx context.Context, clientID, clientSecret string) error {
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return t.refresh(ctx, clientID, clientSecret, client, tokenURL)
}

func (t *Tokens) refresh(
	ctx context.Context,
	clientID, clientSecret string,
	client *http.Client,
	endpoint string,
) error {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {t.RefreshToken},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", version.UserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("token refresh failed: %w", ourahttp.StatusError(resp.StatusCode))
	}

	const maxTokenResponse = 64 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenResponse+1))
	if err != nil {
		return fmt.Errorf("read token response: %w", err)
	}
	var next Tokens
	if len(body) > maxTokenResponse || json.Unmarshal(body, &next) != nil {
		return errors.New("invalid token response JSON")
	}
	if strings.TrimSpace(next.AccessToken) == "" || strings.TrimSpace(next.RefreshToken) == "" ||
		!validExpiry(next.ExpiresIn) || (next.TokenType != "" && !strings.EqualFold(next.TokenType, "bearer")) {
		return errors.New("invalid credentials in token response")
	}
	next.obtainedAt = time.Now()

	*t = next
	return nil
}

func validExpiry(seconds int) bool {
	return seconds > 0 && int64(seconds) <= maxExpirySeconds
}
