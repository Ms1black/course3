// Package auth owns owner registration and revocable opaque sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

var (
	ErrInvalid      = errors.New("invalid input")
	ErrUnauthorized = errors.New("unauthorized")
	ErrEmailTaken   = errors.New("email already registered")
	ErrForbidden    = errors.New("owner required")
	ErrExists       = errors.New("owner already installed")
	ErrLimited      = errors.New("authentication rate limited")
)

type User struct {
	ID, Email string
	Owner     bool
}
type Session struct {
	User    User
	Kind    string
	Expires time.Time
}
type Grant struct {
	Token, CSRF string
	Session     Session
}
type Repository interface {
	CreateMember(context.Context, string, string, string) (User, error)
	CreateOwner(context.Context, string, string) (User, error)
	Credentials(context.Context, string) (User, string, error)
	SaveSession(context.Context, User, []byte, string, time.Time) error
	FindSession(context.Context, []byte) (Session, error)
	Revoke(context.Context, []byte) error
	Rotate(context.Context, []byte, []byte, time.Time) error
}
type Service struct {
	repo     Repository
	ttl      time.Duration
	mu       sync.Mutex
	window   time.Time
	attempts int
	hashing  chan struct{}
}

func New(repo Repository, ttl time.Duration) *Service {
	return &Service{repo: repo, ttl: ttl, hashing: make(chan struct{}, 2)}
}
func (s *Service) permit() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.window) >= time.Minute {
		s.window = time.Now()
		s.attempts = 0
	}
	if s.attempts >= 10 {
		return ErrLimited
	}
	s.attempts++
	return nil
}
func (s *Service) acquire(ctx context.Context) error {
	select {
	case s.hashing <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func emailAddress(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	a, e := mail.ParseAddress(value)
	if e != nil || a.Address != value || len(value) > 254 {
		return "", ErrInvalid
	}
	return value, nil
}
func (s *Service) Setup(ctx context.Context, email, password string) (User, error) {
	email, e := emailAddress(email)
	if e != nil {
		return User{}, e
	}
	hash, e := s.passwordHash(ctx, password)
	if e != nil {
		return User{}, e
	}
	return s.repo.CreateOwner(ctx, email, hash)
}
func (s *Service) CreateMember(ctx context.Context, actor User, email, password string) (User, error) {
	if !actor.Owner {
		return User{}, ErrForbidden
	}
	email, e := emailAddress(email)
	if e != nil {
		return User{}, e
	}
	hash, e := s.passwordHash(ctx, password)
	if e != nil {
		return User{}, e
	}
	return s.repo.CreateMember(ctx, actor.ID, email, hash)
}
func (s *Service) passwordHash(ctx context.Context, password string) (string, error) {
	if len(password) < 12 || len(password) > 1024 {
		return "", ErrInvalid
	}
	if e := s.permit(); e != nil {
		return "", e
	}
	if e := s.acquire(ctx); e != nil {
		return "", e
	}
	defer func() { <-s.hashing }()
	salt := make([]byte, 16)
	if _, e := rand.Read(salt); e != nil {
		return "", e
	}
	hash := argon2.IDKey([]byte(password), salt, 3, 64*1024, 1, 32)
	encoded := fmt.Sprintf("$argon2id$v=19$m=65536,t=3,p=1$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash))
	return encoded, nil
}
func validPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=65536,t=3,p=1" {
		return false
	}
	salt, e := base64.RawStdEncoding.DecodeString(parts[4])
	if e != nil || len(salt) != 16 {
		return false
	}
	want, e := base64.RawStdEncoding.DecodeString(parts[5])
	if e != nil || len(want) != 32 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, 3, 64*1024, 1, 32)
	return subtle.ConstantTimeCompare(got, want) == 1
}
func (s *Service) Login(ctx context.Context, email, password, kind string) (Grant, error) {
	if kind != "web" && kind != "native" {
		return Grant{}, ErrInvalid
	}
	if len(password) > 1024 {
		return Grant{}, ErrInvalid
	}
	if e := s.permit(); e != nil {
		return Grant{}, e
	}
	email, e := emailAddress(email)
	if e != nil {
		return Grant{}, ErrUnauthorized
	}
	if e = s.acquire(ctx); e != nil {
		return Grant{}, e
	}
	defer func() { <-s.hashing }()
	user, hash, e := s.repo.Credentials(ctx, email)
	if e != nil && !errors.Is(e, ErrUnauthorized) {
		return Grant{}, e
	}
	if errors.Is(e, ErrUnauthorized) { // Equal-cost verification for an unknown account.
		hash = "$argon2id$v=19$m=65536,t=3,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	}
	if !validPassword(hash, password) || e != nil {
		return Grant{}, ErrUnauthorized
	}
	token, e := newToken()
	if e != nil {
		return Grant{}, e
	}
	expires := time.Now().UTC().Add(s.ttl)
	if e = s.repo.SaveSession(ctx, user, digest(token), kind, expires); e != nil {
		return Grant{}, e
	}
	return Grant{token, CSRF(token), Session{user, kind, expires}}, nil
}
func newToken() (string, error) {
	b := make([]byte, 32)
	_, e := rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b), e
}
func digest(token string) []byte { h := sha256.Sum256([]byte(token)); return h[:] }
func CSRF(token string) string {
	h := sha256.Sum256([]byte("csrf:" + token))
	return base64.RawURLEncoding.EncodeToString(h[:])
}
func (s *Service) Authenticate(ctx context.Context, token, kind string) (Session, error) {
	b, e := base64.RawURLEncoding.DecodeString(token)
	if e != nil || len(b) != 32 {
		return Session{}, ErrUnauthorized
	}
	session, e := s.repo.FindSession(ctx, digest(token))
	if e != nil {
		return Session{}, e
	}
	if session.Kind != kind || !time.Now().Before(session.Expires) {
		return Session{}, ErrUnauthorized
	}
	return session, nil
}
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.Revoke(ctx, digest(token))
}
func (s *Service) Refresh(ctx context.Context, token, kind string) (Grant, error) {
	session, e := s.Authenticate(ctx, token, kind)
	if e != nil {
		return Grant{}, e
	}
	next, e := newToken()
	if e != nil {
		return Grant{}, e
	}
	session.Expires = time.Now().UTC().Add(s.ttl)
	if e = s.repo.Rotate(ctx, digest(token), digest(next), session.Expires); e != nil {
		return Grant{}, e
	}
	return Grant{next, CSRF(next), session}, nil
}
