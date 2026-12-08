package auth

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type memory struct {
	mu       sync.Mutex
	u        User
	hash     string
	sessions map[string]Session
}

func (m *memory) CreateOwner(_ context.Context, email, hash string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.u.ID != "" {
		return User{}, ErrExists
	}
	m.u = User{ID: "f67274e9-362f-432b-adc6-c8eb73bc096f", Email: email, Owner: true}
	m.hash = hash
	return m.u, nil
}
func (m *memory) Credentials(_ context.Context, email string) (User, string, error) {
	if email != m.u.Email {
		return User{}, "", ErrUnauthorized
	}
	return m.u, m.hash, nil
}
func (m *memory) SaveSession(_ context.Context, u User, h []byte, k string, e time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[string(h)] = Session{u, k, e}
	return nil
}
func (m *memory) FindSession(_ context.Context, h []byte) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[string(h)]
	if !ok {
		return s, ErrUnauthorized
	}
	return s, nil
}
func (m *memory) Revoke(_ context.Context, h []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, string(h))
	return nil
}
func (m *memory) Rotate(_ context.Context, old, next []byte, e time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[string(old)]
	if !ok {
		return ErrUnauthorized
	}
	delete(m.sessions, string(old))
	s.Expires = e
	m.sessions[string(next)] = s
	return nil
}
func TestLifecycle(t *testing.T) {
	ctx := context.Background()
	m := &memory{sessions: map[string]Session{}}
	s := New(m, time.Hour)
	if _, e := s.Setup(ctx, "owner@example.test", "short"); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	u, e := s.Setup(ctx, "owner@example.test", "a-long-test-password")
	if e != nil || u.ID == "1" {
		t.Fatal(e)
	}
	if m.hash == "a-long-test-password" || !validPassword(m.hash, "a-long-test-password") {
		t.Fatal("password hashing")
	}
	if _, e = s.Setup(ctx, "second@example.test", "a-long-test-password"); !errors.Is(e, ErrExists) {
		t.Fatal(e)
	}
	if _, e = s.Login(ctx, u.Email, "wrong", "native"); !errors.Is(e, ErrUnauthorized) {
		t.Fatal(e)
	}
	g, e := s.Login(ctx, u.Email, "a-long-test-password", "native")
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := m.sessions[g.Token]; ok {
		t.Fatal("raw token persisted")
	}
	if _, e = s.Authenticate(ctx, g.Token, "web"); !errors.Is(e, ErrUnauthorized) {
		t.Fatal("client kind bypass")
	}
	next, e := s.Refresh(ctx, g.Token, "native")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Authenticate(ctx, g.Token, "native"); !errors.Is(e, ErrUnauthorized) {
		t.Fatal("old token valid")
	}
	if e = s.Logout(ctx, next.Token); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Authenticate(ctx, next.Token, "native"); !errors.Is(e, ErrUnauthorized) {
		t.Fatal("revoked token valid")
	}
}
func TestExpiryAndRateLimit(t *testing.T) {
	m := &memory{sessions: map[string]Session{}}
	s := New(m, time.Hour)
	token, _ := newToken()
	m.sessions[string(digest(token))] = Session{Kind: "native", Expires: time.Now().Add(-time.Second)}
	if _, e := s.Authenticate(context.Background(), token, "native"); !errors.Is(e, ErrUnauthorized) {
		t.Fatal(e)
	}
	for i := 0; i < 10; i++ {
		if e := s.permit(); e != nil {
			t.Fatal(e)
		}
	}
	if !errors.Is(s.permit(), ErrLimited) {
		t.Fatal("missing limit")
	}
}

func (m *memory) CreateMember(ctx context.Context, owner, email, hash string) (User, error) {
	return User{Email: email}, nil
}
