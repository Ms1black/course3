package documents

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

type repo struct {
	owned bool
	fail  bool
	doc   Document
	allow bool
}

func (r *repo) TaskOwned(context.Context, string, string) (bool, error) { return r.owned, nil }
func (r *repo) Insert(_ context.Context, d Document) (Document, error) {
	if r.fail {
		return d, errors.New("storage failed")
	}
	r.doc = d
	return d, nil
}
func (r *repo) Find(_ context.Context, owner, id string) (Document, error) {
	if r.doc.Owner != owner {
		return Document{}, ErrNotFound
	}
	return r.doc, nil
}
func (r *repo) SetConsent(_ context.Context, _ string, a bool) error { r.allow = a; return nil }
func (r *repo) Consent(context.Context, string) (bool, error)        { return r.allow, nil }

type files map[string][]byte

func (f files) Put(k string, b []byte) error { f[k] = b; return nil }
func (f files) Get(k string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(string(f[k]))), nil
}
func (f files) Delete(k string) error { delete(f, k); return nil }
func TestAdmissionAndOwnership(t *testing.T) {
	ctx := context.Background()
	r := &repo{owned: true}
	f := files{}
	s := New(r, f, 20)
	task := "58cc4df6-9cd1-40fb-ac85-0b3452a7d877"
	for _, tc := range []struct {
		name, media, body string
		want              error
	}{
		{"../secret.pdf", "application/pdf", "%PDF-1.7\n", ErrInvalid}, {"..\\secret.pdf", "application/pdf", "%PDF-1.7\n", ErrInvalid},
		{"ok.pdf", "text/plain", "%PDF-1.7\n", ErrInvalid}, {"ok.pdf", "application/pdf", "not a pdf", ErrInvalid}, {"ok.pdf", "application/pdf", "%PDF-1.7" + strings.Repeat("x", 20), ErrTooLarge},
	} {
		if _, e := s.Upload(ctx, "owner", task, tc.name, tc.media, strings.NewReader(tc.body)); !errors.Is(e, tc.want) {
			t.Fatalf("%s: %v", tc.name, e)
		}
	}
	r.owned = false
	if _, e := s.Upload(ctx, "other", task, "ok.pdf", "application/pdf", strings.NewReader("%PDF-1.7\n")); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	r.owned = true
	d, e := s.Upload(ctx, "owner", task, "ok.pdf", "application/pdf", strings.NewReader("%PDF-1.7\n"))
	if e != nil || !ValidID(d.Key) || d.Key == d.Name {
		t.Fatal(d, e)
	}
	if _, _, e = s.Download(ctx, "other", task); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	r.fail = true
	before := len(f)
	_, e = s.Upload(ctx, "owner", task, "ok.pdf", "application/pdf", strings.NewReader("%PDF-1.7\n"))
	if e == nil || len(f) != before {
		t.Fatal("failed metadata left file")
	}
	for _, v := range []bool{true, false} {
		if e = s.SetConsent(ctx, "owner", v); e != nil {
			t.Fatal(e)
		}
		got, _ := s.Consent(ctx, "owner")
		if got != v {
			t.Fatal("consent")
		}
	}
}
