package tests

import (
	"bytes"
	"context"
	"course3/apps/api/internal/auth"
	authpg "course3/apps/api/internal/auth/postgres"
	"course3/apps/api/internal/documents"
	"course3/apps/api/internal/documents/local"
	"course3/apps/api/internal/documents/poppler"
	docpg "course3/apps/api/internal/documents/postgres"
	"course3/apps/api/internal/tasks"
	taskpg "course3/apps/api/internal/tasks/postgres"
	"course3/apps/api/internal/transport/httpapi"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func database(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated PostgreSQL integration database")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	schema := fmt.Sprintf("identity_%d", time.Now().UnixNano())
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close(); _, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	paths, _ := filepath.Glob("../migrations/*.up.sql")
	for _, path := range paths {
		sql, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(ctx, string(sql)); e != nil {
			t.Fatal(e)
		}
	}
	return db
}
func TestIdentityFilesIntegration(t *testing.T) {
	db := database(t)
	ctx := context.Background()
	ar := authpg.New(db)
	// Two independent transactions race for the singleton bootstrap lock.
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, e := ar.CreateOwner(ctx, fmt.Sprintf("owner%d@test.invalid", i), "fixture")
			results <- e
		}(i)
	}
	wg.Wait()
	close(results)
	success, conflict := 0, 0
	for e := range results {
		if e == nil {
			success++
		} else if e == auth.ErrExists {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal(success, conflict)
	}
	// Reset only this test's private schema to exercise the real password/HTTP flow.
	if _, e := db.Exec(ctx, "UPDATE owner_bootstrap SET user_id=NULL; DELETE FROM users"); e != nil {
		t.Fatal(e)
	}
	files, e := local.New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer files.Close()
	as := auth.New(ar, time.Hour)
	ds := documents.New(docpg.New(db), files, 1024)
	taskService := tasks.New(taskpg.New(db))
	handler := httpapi.New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, httpapi.Options{Identity: as, Documents: ds, Text: documents.NewTextService(docpg.New(db), files, poppler.New()), Tasks: taskService, WebOrigin: "https://client.test", MaxUploadBytes: 1024})
	server := httptest.NewTLSServer(handler)
	defer server.Close()
	client := server.Client()
	request := func(method, path, body, token string, want int) map[string]any {
		t.Helper()
		r, _ := http.NewRequest(method, server.URL+path, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		resp, e := client.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, b)
		}
		out := map[string]any{}
		_ = json.Unmarshal(b, &out)
		return out
	}
	request("GET", "/v1/me", "", "", 401)
	owner := request("POST", "/v1/setup/owner", `{"email":"owner@test.invalid","password":"long-test-password"}`, "", 201)["id"].(string)
	request("POST", "/v1/setup/owner", `{"email":"other@test.invalid","password":"long-test-password"}`, "", 409)
	grant := request("POST", "/v1/auth/login", `{"email":"owner@test.invalid","password":"long-test-password","client":"native"}`, "", 200)
	token := grant["access_token"].(string)
	request("GET", "/v1/me", "", token, 200)
	request("PUT", "/v1/consent/ai", `{"allowed":true,"user_id":"other"}`, token, 422)
	request("PUT", "/v1/consent/ai", `{"allowed":true}`, token, 200)
	if !request("GET", "/v1/consent/ai", "", token, 200)["allowed"].(bool) {
		t.Fatal("consent not persisted")
	}
	request("PUT", "/v1/consent/ai", `{"allowed":false}`, token, 200)
	var task, other, foreign string
	task = request("POST", "/v1/tasks", `{"title":"PDF fixture"}`, token, 201)["id"].(string)
	if e = db.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES('foreign@test.invalid','fixture') RETURNING id::text").Scan(&other); e != nil {
		t.Fatal(e)
	}
	if e = db.QueryRow(ctx, "INSERT INTO tasks(user_id,title) VALUES($1,'foreign') RETURNING id::text", other).Scan(&foreign); e != nil {
		t.Fatal(e)
	}
	upload := func(task, name, data string, want int) string {
		t.Helper()
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, name))
		h.Set("Content-Type", "application/pdf")
		p, _ := m.CreatePart(h)
		_, _ = p.Write([]byte(data))
		m.Close()
		r, _ := http.NewRequest("POST", server.URL+"/v1/tasks/"+task+"/documents", &b)
		r.Header.Set("Content-Type", m.FormDataContentType())
		r.Header.Set("Authorization", "Bearer "+token)
		resp, e := client.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("upload: %d %s", resp.StatusCode, raw)
		}
		var d map[string]any
		_ = json.Unmarshal(raw, &d)
		id, _ := d["id"].(string)
		return id
	}
	upload(foreign, "file.pdf", "%PDF-1.7\n", 404)
	upload(task, "../escape.pdf", "%PDF-1.7\n", 422)
	upload(task, "file.pdf", "bad file", 422)
	upload(task, "file.pdf", string(bytes.Repeat([]byte("x"), 1025)), 413)
	id := upload(task, "file.pdf", "%PDF-1.7\n", 201)
	request("GET", "/v1/documents/"+id, "", token, 200)
	if _, _, e = ds.Download(ctx, other, id); e != documents.ErrNotFound {
		t.Fatal("foreign download", e)
	}
	for _, sample := range []struct{ name, status, text string }{{"text", "ready", "Read chapter three"}, {"scan", "unsupported", ""}} {
		data, e := os.ReadFile("testdata/" + sample.name + ".pdf")
		if e != nil {
			t.Fatal(e)
		}
		uploaded := upload(task, sample.name+".pdf", string(data), 201)
		path := "/v1/documents/" + uploaded + "/parse"
		request("POST", path, "", "", 401)
		for attempt := 0; attempt < 2; attempt++ {
			result := request("POST", path, "", token, 200)
			if result["parse_status"] != sample.status || result["text"] != sample.text {
				t.Fatal("unexpected PDF result", sample.name, result["parse_status"])
			}
		}
	}
	if result := request("POST", "/v1/documents/"+id+"/parse", "", token, 200); result["parse_status"] != "failed" {
		t.Fatal("invalid PDF accepted")
	}
	if e = taskService.Delete(ctx, owner, task, 1); e != nil {
		t.Fatal(e)
	}
	request("GET", "/v1/documents/"+id, "", token, 404)
	request("POST", "/v1/documents/"+id+"/parse", "", token, 404)
	upload(task, "file.pdf", "%PDF-1.7\n", 404)
	next := request("POST", "/v1/auth/refresh", "", token, 200)["access_token"].(string)
	request("GET", "/v1/me", "", token, 401)
	request("POST", "/v1/auth/logout", "", next, 204)
	request("GET", "/v1/me", "", next, 401)
}
