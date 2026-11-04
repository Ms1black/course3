// Package documents owns file admission, ownership and revocable AI consent.
package documents

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"
)

var (
	ErrInvalid  = errors.New("invalid document")
	ErrTooLarge = errors.New("document too large")
	ErrNotFound = errors.New("document not found")
)
var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func ValidID(s string) bool { return uuid.MatchString(s) }

type Document struct {
	ID, Owner, TaskID, Name, Key string
	Size                         int64
	SHA256                       []byte
}
type Repository interface {
	TaskOwned(context.Context, string, string) (bool, error)
	Insert(context.Context, Document) (Document, error)
	Find(context.Context, string, string) (Document, error)
	SetConsent(context.Context, string, bool) error
	Consent(context.Context, string) (bool, error)
}
type Storage interface {
	Put(string, []byte) error
	Get(string) (io.ReadCloser, error)
	Delete(string) error
}
type Service struct {
	repo  Repository
	files Storage
	max   int64
}

func New(r Repository, f Storage, max int64) *Service { return &Service{r, f, max} }
func (s *Service) Upload(ctx context.Context, owner, task, name, media string, body io.Reader) (Document, error) {
	if !ValidID(task) || name == "" || len(name) > 255 || strings.ContainsAny(name, "/\\") || name == "." || name == ".." || strings.IndexFunc(name, unicode.IsControl) >= 0 || media != "application/pdf" {
		return Document{}, ErrInvalid
	}
	ok, e := s.repo.TaskOwned(ctx, owner, task)
	if e != nil {
		return Document{}, e
	}
	if !ok {
		return Document{}, ErrNotFound
	}
	data, e := io.ReadAll(io.LimitReader(body, s.max+1))
	if e != nil {
		return Document{}, ErrInvalid
	}
	if int64(len(data)) > s.max {
		return Document{}, ErrTooLarge
	}
	if len(data) < 8 || !strings.HasPrefix(string(data[:8]), "%PDF-") {
		return Document{}, ErrInvalid
	}
	b := make([]byte, 16)
	if _, e = rand.Read(b); e != nil {
		return Document{}, e
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	key := fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
	sum := sha256.Sum256(data)
	d := Document{Owner: owner, TaskID: task, Name: name, Key: key, Size: int64(len(data)), SHA256: sum[:]}
	if e = s.files.Put(key, data); e != nil {
		return Document{}, errors.New("file storage unavailable")
	}
	saved, e := s.repo.Insert(ctx, d)
	if e != nil {
		_ = s.files.Delete(key)
		return Document{}, e
	}
	return saved, nil
}
func (s *Service) Download(ctx context.Context, owner, id string) (Document, io.ReadCloser, error) {
	if !ValidID(id) {
		return Document{}, nil, ErrNotFound
	}
	d, e := s.repo.Find(ctx, owner, id)
	if e != nil {
		return d, nil, e
	}
	f, e := s.files.Get(d.Key)
	if e != nil {
		return Document{}, nil, errors.New("file storage unavailable")
	}
	return d, f, nil
}
func (s *Service) SetConsent(ctx context.Context, owner string, allow bool) error {
	return s.repo.SetConsent(ctx, owner, allow)
}
func (s *Service) Consent(ctx context.Context, owner string) (bool, error) {
	return s.repo.Consent(ctx, owner)
}
