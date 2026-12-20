package server

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func jwtSubject(t *testing.T, token string) string {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("malformed JWT: %q", token)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode JWT payload: %v", err)
	}
	var claims struct {
		Subject string `json:"sub"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatalf("parse JWT payload: %v", err)
	}
	return claims.Subject
}

func TestAuthLoginUsesArnoexUsername(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.pg.SetSetting(authPassKey, string(hash)); err != nil {
		t.Fatal(err)
	}
	s := &Server{m: m, jwtKey: []byte("test-key-32-bytes-long-for-session")}

	login := func(username, password string) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"username": username, "password": password})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(string(body)))
		s.authLogin(rec, req)
		return rec
	}

	for _, username := range []string{adminUsername, legacyAdminUsername} {
		rec := login(username, "test-password-123")
		if rec.Code != http.StatusOK {
			t.Fatalf("login(%q) status=%d body=%s", username, rec.Code, rec.Body.String())
		}
		var payload struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("login(%q) response: %v", username, err)
		}
		if got := jwtSubject(t, payload.Token); got != adminUsername {
			t.Fatalf("login(%q) token subject=%q, want %q", username, got, adminUsername)
		}
	}

	for _, tc := range []struct{ username, password string }{
		{adminUsername, "wrong-password"},
		{"unknown-user", "test-password-123"},
		{"arnoex", "test-password-123"},
	} {
		if rec := login(tc.username, tc.password); rec.Code != http.StatusUnauthorized {
			t.Fatalf("login(%q, %q) status=%d, want 401", tc.username, tc.password, rec.Code)
		}
	}
}
