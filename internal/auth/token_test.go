package auth

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExpired(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name   string
		tokens Tokens
		want   bool
	}{
		{
			name:   "fresh token",
			tokens: Tokens{AccessToken: "a", ExpiresIn: 3600, obtainedAt: now},
			want:   false,
		},
		{
			name:   "past expiry",
			tokens: Tokens{AccessToken: "a", ExpiresIn: 3600, obtainedAt: now.Add(-2 * time.Hour)},
			want:   true,
		},
		{
			name:   "inside the one minute margin",
			tokens: Tokens{AccessToken: "a", ExpiresIn: 3600, obtainedAt: now.Add(-3599 * time.Second)},
			want:   true,
		},
		{
			name:   "no access token",
			tokens: Tokens{ExpiresIn: 3600, obtainedAt: now},
			want:   true,
		},
		{
			name:   "missing expires_in",
			tokens: Tokens{AccessToken: "a", obtainedAt: now},
			want:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tokens.Expired(); got != tt.want {
				t.Errorf("Expired() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLoadUsesFileModTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	writeTokenFile(t, path, `{"access_token":"a","refresh_token":"r","expires_in":3600}`)

	issuedAt := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(path, issuedAt, issuedAt); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	tokens, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if tokens.obtainedAt.Unix() != issuedAt.Unix() {
		t.Errorf("obtainedAt = %v, want %v", tokens.obtainedAt, issuedAt)
	}
	if !tokens.Expired() {
		t.Error("Expired() = false, want true for a token issued two hours ago")
	}
}

func TestSaveOmitsObtainedAt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")

	tokens := &Tokens{
		AccessToken:  "new-access",
		RefreshToken: "new-refresh",
		ExpiresIn:    3600,
		obtainedAt:   time.Now(),
	}
	if err := tokens.Save(path); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if bytes.Contains(data, []byte("obtained_at")) {
		t.Error("saved file contains obtained_at; it must stay out of the on-disk format")
	}
	if !json.Valid(data) {
		t.Errorf("saved file is not valid JSON: %s", data)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("file mode = %o, want 600", perm)
	}
}

func writeTokenFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write token file: %v", err)
	}
}
