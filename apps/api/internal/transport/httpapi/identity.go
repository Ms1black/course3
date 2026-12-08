package httpapi

import (
	"bytes"
	"context"
	"course3/apps/api/internal/auth"
	"course3/apps/api/internal/documents"
	"course3/apps/api/internal/tasks"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"
)

// Narrow interfaces keep HTTP independent of persistence adapters.
type Identity interface {
	CreateMember(context.Context, auth.User, string, string) (auth.User, error)
	Setup(context.Context, string, string) (auth.User, error)
	Login(context.Context, string, string, string) (auth.Grant, error)
	Authenticate(context.Context, string, string) (auth.Session, error)
	Logout(context.Context, string) error
	Refresh(context.Context, string, string) (auth.Grant, error)
}
type Documents interface {
	Upload(context.Context, string, string, string, string, io.Reader) (documents.Document, error)
	Download(context.Context, string, string) (documents.Document, io.ReadCloser, error)
	SetConsent(context.Context, string, bool) error
	Consent(context.Context, string) (bool, error)
}

const sessionCookie = "__Host-y_session"

func (a *api) businessError(w http.ResponseWriter, r *http.Request, e error) {
	status, code, msg := 500, "INTERNAL", "Internal server error"
	switch {
	case errors.Is(e, auth.ErrInvalid), errors.Is(e, documents.ErrInvalid), errors.Is(e, tasks.ErrInvalid):
		status, code, msg = 422, "INVALID_INPUT", "Invalid input"
	case errors.Is(e, auth.ErrUnauthorized):
		status, code, msg = 401, "UNAUTHORIZED", "Authentication required"
	case errors.Is(e, auth.ErrForbidden):
		status, code, msg = 403, "FORBIDDEN", "Owner required"
	case errors.Is(e, auth.ErrEmailTaken):
		status, code, msg = 409, "EMAIL_TAKEN", "Email already registered"
	case errors.Is(e, auth.ErrExists):
		status, code, msg = 409, "OWNER_EXISTS", "Owner already installed"
	case errors.Is(e, auth.ErrLimited):
		status, code, msg = 429, "RATE_LIMITED", "Try again later"
		w.Header().Set("Retry-After", "60")
	case errors.Is(e, tasks.ErrConflict):
		status, code, msg = 409, "VERSION_CONFLICT", "Task version or state conflict"
	case errors.Is(e, documents.ErrNotFound), errors.Is(e, tasks.ErrNotFound):
		status, code, msg = 404, "NOT_FOUND", "Document or task not found"
	case errors.Is(e, documents.ErrTooLarge):
		status, code, msg = 413, "TOO_LARGE", "Document exceeds size limit"
	}
	failure(w, r, status, code, msg)
}
func decode(w http.ResponseWriter, r *http.Request, v any) error { return decodeLimit(w, r, v, 4096) }
func decodeLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		return auth.ErrInvalid
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e = d.Decode(v); e != nil {
		return auth.ErrInvalid
	}
	if d.Decode(new(any)) != io.EOF {
		return auth.ErrInvalid
	}
	return nil
}
func (a *api) sensitive(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if r.TLS == nil && !net.ParseIP(host).IsLoopback() && !a.options.LocalPortOnly {
			failure(w, r, 403, "TLS_REQUIRED", "TLS required")
			return
		}
		timeout := a.options.RequestTimeout
		if timeout == 0 {
			timeout = 10 * time.Second
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		next(w, r.WithContext(ctx))
	}
}
func (a *api) originOK(r *http.Request) bool {
	return r.Header.Get("Origin") == a.options.WebOrigin && a.options.WebOrigin != ""
}
func (a *api) setup(w http.ResponseWriter, r *http.Request) {
	// First installation is local-only and never creates a session implicitly.
	if r.Header.Get("Origin") != "" && !a.originOK(r) {
		failure(w, r, 403, "FORBIDDEN", "Origin rejected")
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if e := decode(w, r, &in); e != nil {
		a.businessError(w, r, e)
		return
	}
	u, e := a.options.Identity.Setup(r.Context(), in.Email, in.Password)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	writeJSON(w, 201, map[string]string{"id": u.ID, "email": u.Email})
}
func (a *api) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Client   string `json:"client"`
	}
	if e := decode(w, r, &in); e != nil {
		a.businessError(w, r, e)
		return
	}
	if in.Client == "web" && !a.originOK(r) || in.Client == "native" && r.Header.Get("Origin") != "" {
		failure(w, r, 403, "FORBIDDEN", "Origin rejected")
		return
	}
	g, e := a.options.Identity.Login(r.Context(), in.Email, in.Password, in.Client)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	a.grant(w, g)
}
func (a *api) grant(w http.ResponseWriter, g auth.Grant) {
	out := map[string]any{"user": map[string]string{"id": g.Session.User.ID, "email": g.Session.User.Email}, "expires_at": g.Session.Expires}
	if g.Session.Kind == "web" {
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: g.Token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: g.Session.Expires})
		out["csrf_token"] = g.CSRF
	} else {
		out["access_token"] = g.Token
		out["token_type"] = "Bearer"
	}
	writeJSON(w, 200, out)
}

type principal struct {
	session     auth.Session
	token, kind string
}

func (a *api) guard(next func(http.ResponseWriter, *http.Request, principal)) http.HandlerFunc {
	return a.sensitive(func(w http.ResponseWriter, r *http.Request) {
		token, kind := "", "web"
		header := r.Header.Get("Authorization")
		cookie, e := r.Cookie(sessionCookie)
		if header != "" {
			if e == nil || !strings.HasPrefix(header, "Bearer ") {
				a.businessError(w, r, auth.ErrUnauthorized)
				return
			}
			token = strings.TrimPrefix(header, "Bearer ")
			kind = "native"
		} else if e == nil {
			token = cookie.Value
		}
		s, e := a.options.Identity.Authenticate(r.Context(), token, kind)
		if e != nil {
			a.businessError(w, r, e)
			return
		}
		if kind == "web" && r.Method != "GET" {
			if !a.originOK(r) || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(auth.CSRF(token))) != 1 {
				failure(w, r, 403, "CSRF_REJECTED", "CSRF validation failed")
				return
			}
		}
		next(w, r, principal{s, token, kind})
	})
}
func (a *api) me(w http.ResponseWriter, r *http.Request, p principal) {
	out := map[string]any{"id": p.session.User.ID, "email": p.session.User.Email, "is_owner": p.session.User.Owner}
	if p.kind == "web" {
		out["csrf_token"] = auth.CSRF(p.token)
	}
	writeJSON(w, 200, out)
}
func (a *api) logout(w http.ResponseWriter, r *http.Request, p principal) {
	if e := a.options.Identity.Logout(r.Context(), p.token); e != nil {
		a.businessError(w, r, e)
		return
	}
	if p.kind == "web" {
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	}
	w.WriteHeader(204)
}
func (a *api) refresh(w http.ResponseWriter, r *http.Request, p principal) {
	g, e := a.options.Identity.Refresh(r.Context(), p.token, p.kind)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	a.grant(w, g)
}
func (a *api) upload(w http.ResponseWriter, r *http.Request, p principal) {
	limit := a.options.MaxUploadBytes
	r.Body = http.MaxBytesReader(w, r.Body, limit+65536)
	reader, e := r.MultipartReader()
	if e != nil {
		a.businessError(w, r, documents.ErrInvalid)
		return
	}
	part, e := reader.NextPart()
	if e != nil || part.FormName() != "file" {
		a.businessError(w, r, documents.ErrInvalid)
		return
	}
	defer part.Close()
	// Parse the original filename: multipart.FileName strips traversal components.
	_, params, e := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
	if e != nil {
		a.businessError(w, r, documents.ErrInvalid)
		return
	}
	// Read at most one bounded file; reject additional form fields including user_id.
	data, e := io.ReadAll(io.LimitReader(part, limit+1))
	if e != nil {
		a.businessError(w, r, documents.ErrInvalid)
		return
	}
	if int64(len(data)) > limit {
		a.businessError(w, r, documents.ErrTooLarge)
		return
	}
	if _, e = reader.NextPart(); e != io.EOF {
		a.businessError(w, r, documents.ErrInvalid)
		return
	}
	d, e := a.options.Documents.Upload(r.Context(), p.session.User.ID, r.PathValue("task"), params["filename"], part.Header.Get("Content-Type"), bytes.NewReader(data))
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	writeJSON(w, 201, map[string]any{"id": d.ID, "task_id": d.TaskID, "filename": d.Name, "size_bytes": d.Size, "media_type": "application/pdf", "parse_status": "pending"})
}
func (a *api) download(w http.ResponseWriter, r *http.Request, p principal) {
	d, f, e := a.options.Documents.Download(r.Context(), p.session.User.ID, r.PathValue("document"))
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": d.Name}))
	_, _ = io.Copy(w, f)
}
func (a *api) consent(w http.ResponseWriter, r *http.Request, p principal) {
	if r.Method == "PUT" {
		var in struct {
			Allowed *bool `json:"allowed"`
		}
		if e := decode(w, r, &in); e != nil || in.Allowed == nil {
			a.businessError(w, r, auth.ErrInvalid)
			return
		}
		if e := a.options.Documents.SetConsent(r.Context(), p.session.User.ID, *in.Allowed); e != nil {
			a.businessError(w, r, e)
			return
		}
	}
	allow, e := a.options.Documents.Consent(r.Context(), p.session.User.ID)
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	writeJSON(w, 200, map[string]bool{"allowed": allow})
}

func (a *api) parsePDF(w http.ResponseWriter, r *http.Request, p principal) {
	result, e := a.options.Text.Parse(r.Context(), p.session.User.ID, r.PathValue("document"))
	if e != nil {
		a.businessError(w, r, e)
		return
	}
	writeJSON(w, 200, map[string]string{"parse_status": result.Status, "text": result.Text})
}

func (a *api) createMember(w http.ResponseWriter, r *http.Request, p principal) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &input); err != nil {
		a.businessError(w, r, err)
		return
	}
	user, err := a.options.Identity.CreateMember(r.Context(), p.session.User, input.Email, input.Password)
	if err != nil {
		a.businessError(w, r, err)
		return
	}
	writeJSON(w, 201, map[string]string{"id": user.ID, "email": user.Email})
}
