package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/VictorHeDev/oura-health/internal/version"
)

const tokenURL = "https://api.ouraring.com/oauth/token"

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
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", path, err)
	}

	data, err := os.ReadFile(path)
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

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// Expired leaves a one minute margin so a token does not expire mid-request.
func (t *Tokens) Expired() bool {
	if t.AccessToken == "" || t.ExpiresIn <= 0 {
		return true
	}
	return time.Now().After(t.obtainedAt.Add(time.Duration(t.ExpiresIn)*time.Second - time.Minute))
}

// Refresh exchanges the refresh token for a new token pair. Oura rotates
// refresh tokens, so the receiver is mutated and the caller must Save it.
func (t *Tokens) Refresh(ctx context.Context, clientID, clientSecret string) error {
	return t.refresh(ctx, clientID, clientSecret, http.DefaultClient, tokenURL)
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
		return fmt.Errorf("token refresh failed: %s", resp.Status)
	}

	var next Tokens
	if err := json.NewDecoder(resp.Body).Decode(&next); err != nil {
		return fmt.Errorf("decode token response: %w", err)
	}
	if next.RefreshToken == "" {
		next.RefreshToken = t.RefreshToken
	}
	next.obtainedAt = time.Now()

	*t = next
	return nil
}
