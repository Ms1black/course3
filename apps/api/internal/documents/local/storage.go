package local

import (
	"course3/apps/api/internal/documents"
	"errors"
	"io"
	"os"
)

type Storage struct{ root *os.Root }

func New(path string) (*Storage, error) {
	if e := os.MkdirAll(path, 0700); e != nil {
		return nil, errors.New("file storage unavailable")
	}
	if e := os.Chmod(path, 0700); e != nil {
		return nil, errors.New("file storage unavailable")
	}
	root, e := os.OpenRoot(path)
	if e != nil {
		return nil, errors.New("file storage unavailable")
	}
	return &Storage{root}, nil
}
func (s *Storage) Close() error { return s.root.Close() }
func (s *Storage) Put(key string, data []byte) error {
	if !documents.ValidID(key) {
		return documents.ErrInvalid
	}
	f, e := s.root.OpenFile(key, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		_ = s.root.Remove(key)
	}
	return e
}
func (s *Storage) Get(key string) (io.ReadCloser, error) {
	if !documents.ValidID(key) {
		return nil, documents.ErrInvalid
	}
	return s.root.Open(key)
}
func (s *Storage) Delete(key string) error {
	if !documents.ValidID(key) {
		return documents.ErrInvalid
	}
	return s.root.Remove(key)
}
