package httpapi

import (
	"context"
	"course3/apps/api/internal/auth"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type identityStub struct {
	token   string
	revoked bool
}

func (s *identityStub) Setup(context.Context, string, string) (auth.User, error) {
	return auth.User{ID: "uuid", Email: "owner@test.invalid"}, nil
}
func (s *identityStub) Login(context.Context, string, string, string) (auth.Grant, error) {
	return auth.Grant{Token: s.token, CSRF: auth.CSRF(s.token), Session: auth.Session{Kind: "web", Expires: time.Now().Add(time.Hour)}}, nil
}
func (s *identityStub) Authenticate(_ context.Context, token, kind string) (auth.Session, error) {
	if token != s.token || s.revoked {
		return auth.Session{}, auth.ErrUnauthorized
	}
	return auth.Session{User: auth.User{ID: "owner"}, Kind: kind}, nil
}
func (s *identityStub) Logout(context.Context, string) error { s.revoked = true; return nil }
func (s *identityStub) Refresh(context.Context, string, string) (auth.Grant, error) {
	return auth.Grant{}, nil
}
func TestIdentityGuardAndCSRF(t *testing.T) {
	s := &identityStub{token: base64.RawURLEncoding.EncodeToString(make([]byte, 32))}
	h := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, Options{Identity: s, WebOrigin: "https://localhost:8443"})
	call := func(method, path, body, origin, csrf, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.Header.Set("X-CSRF-Token", csrf)
		if token != "" {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/v1/me", "", "", "", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := call("POST", "/v1/setup/owner", `{"email":"a@b.test","password":"password","user_id":"other"}`, "", "", ""); w.Code != 422 {
		t.Fatal(w.Code)
	}
	w := call("POST", "/v1/auth/login", `{"email":"a@b.test","password":"password","client":"web"}`, "https://localhost:8443", "", "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("unsafe cookie")
	}
	if strings.Contains(w.Body.String(), `"access_token"`) {
		t.Fatal("web token exposed")
	}
	for _, origin := range []string{"", "https://evil.test"} {
		if w = call("POST", "/v1/auth/logout", "", origin, auth.CSRF(s.token), s.token); w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
	if w = call("POST", "/v1/auth/logout", "", "https://localhost:8443", "wrong", s.token); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w = call("POST", "/v1/auth/logout", "", "https://localhost:8443", auth.CSRF(s.token), s.token); w.Code != 204 {
		t.Fatal(w.Code)
	}
	if w = call("GET", "/v1/me", "", "", "", s.token); w.Code != 401 {
		t.Fatal(w.Code)
	}
}

func TestTransportSecurity(t *testing.T) {
	s := &identityStub{token: "valid"}
	var logs strings.Builder
	h := New(nil, slog.New(slog.NewTextHandler(&logs, nil)), nil, Options{Identity: s, WebOrigin: "https://localhost:8443"})
	for _, path := range []string{"/v1/me", "/v1/setup/owner", "/v1/auth/login"} {
		r := httptest.NewRequest("POST", path+"?secret=query", strings.NewReader(`{"password":"secret-password"}`))
		r.RemoteAddr = "192.168.1.2:1234"
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("X-Forwarded-For", "127.0.0.1")
		r.Header.Set("Content-Type", "application/json")
		if path == "/v1/me" {
			r.Method = "GET"
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal(path, w.Code)
		}
	}
	if strings.Contains(logs.String(), "secret") {
		t.Fatal("private data logged")
	}
}

func (s *identityStub) CreateMember(context.Context, auth.User, string, string) (auth.User, error) {
	return auth.User{}, nil
}
