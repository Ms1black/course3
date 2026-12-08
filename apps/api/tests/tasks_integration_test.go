package tests

import (
	"bytes"
	"context"
	"course3/apps/api/internal/auth"
	authpg "course3/apps/api/internal/auth/postgres"
	"course3/apps/api/internal/tasks"
	taskpg "course3/apps/api/internal/tasks/postgres"
	"course3/apps/api/internal/transport/httpapi"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestTaskHTTPIntegration(t *testing.T) {
	ctx := context.Background()
	db := database(t)
	repo := taskpg.New(db)
	service := tasks.New(repo)
	ar := authpg.New(db)
	var owner, other string
	if e := db.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES('task-owner@test.invalid','fixture') RETURNING id::text").Scan(&owner); e != nil {
		t.Fatal(e)
	}
	if e := db.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES('task-other@test.invalid','fixture') RETURNING id::text").Scan(&other); e != nil {
		t.Fatal(e)
	}
	tokenBytes := make([]byte, 32)
	_, _ = rand.Read(tokenBytes)
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	hash := sha256.Sum256([]byte(token))
	if e := ar.SaveSession(ctx, auth.User{ID: owner}, hash[:], "native", time.Now().Add(time.Hour)); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewTLSServer(httpapi.New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, httpapi.Options{Identity: auth.New(ar, time.Hour), Work: tasks.NewWorkService(repo), Tasks: service}))
	defer server.Close()
	client := server.Client()
	type result struct {
		code int
		body map[string]any
		etag string
		err  error
	}
	call := func(method, path, body string, v int64, credential string) result {
		r, _ := http.NewRequest(method, server.URL+path, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		if credential != "" {
			r.Header.Set("Authorization", "Bearer "+credential)
		}
		if v > 0 {
			r.Header.Set("If-Match", fmt.Sprintf("\"%d\"", v))
		}
		resp, e := client.Do(r)
		if e != nil {
			return result{err: e}
		}
		defer resp.Body.Close()
		out := map[string]any{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return result{resp.StatusCode, out, resp.Header.Get("ETag"), nil}
	}
	check := func(method, path, body string, v int64, want int) map[string]any {
		t.Helper()
		r := call(method, path, body, v, token)
		if r.err != nil || r.code != want {
			t.Fatalf("%s %s: %d %v %v", method, path, r.code, r.body, r.err)
		}
		if version, ok := r.body["version"].(float64); ok && r.etag != fmt.Sprintf("\"%.0f\"", version) {
			t.Fatal("ETag disagrees with version")
		}
		return r.body
	}
	if r := call("GET", "/v1/tasks", "", 0, ""); r.code != 401 {
		t.Fatal(r)
	}
	check("POST", "/v1/tasks", `{"title":"x","user_id":"other"}`, 0, 422)
	task := check("POST", "/v1/tasks", `{"title":"Essay","description":"First draft","category":"study","priority":3,"due_at":"2026-12-01T14:00:00+03:00"}`, 0, 201)
	id := task["id"].(string)
	path := "/v1/tasks/" + id
	if task["due_at"] != "2026-12-01T11:00:00Z" {
		t.Fatal(task)
	}
	check("PATCH", path, `{"title":"missing version"}`, 0, 422)
	task = check("PATCH", path, `{"title":"Updated","due_at":null}`, 1, 200)
	if task["due_at"] != nil {
		t.Fatal("deadline not cleared")
	}
	check("PATCH", path, `{"title":"stale"}`, 1, 409)
	recordTask := check("POST", "/v1/tasks", `{"title":"Logged task"}`, 0, 201)
	logPath := "/v1/tasks/" + recordTask["id"].(string)
	recordTask = check("POST", logPath+"/subtasks", `{"title":"Read","estimated_minutes":30}`, 1, 201)
	logSub := recordTask["subtasks"].([]any)[0].(map[string]any)["id"].(string)
	body := fmt.Sprintf(`{"subtask_id":"%s","duration_minutes":12}`, logSub)
	logged := check("POST", "/v1/work-logs", body, 2, 201)
	if logged["remaining_minutes"] != float64(18) || logged["forecast_minutes"] != float64(18) {
		t.Fatal(logged)
	}
	check("POST", "/v1/work-logs", body, 2, 409)
	logged = check("POST", "/v1/work-logs", fmt.Sprintf(`{"subtask_id":"%s","duration_minutes":14,"complete":true}`, logSub), 3, 201)
	if logged["status"] != "done" || logged["remaining_minutes"] != float64(0) {
		t.Fatal(logged)
	}
	var total int
	if e := db.QueryRow(ctx, "SELECT sum(duration_minutes) FROM work_logs WHERE user_id=$1 AND subtask_id=$2", owner, logSub).Scan(&total); e != nil || total != 26 {
		t.Fatal(total, e)
	}
	check("DELETE", logPath, "", 4, 204)
	foreign, e := service.Create(ctx, other, tasks.Fields{Title: "Foreign"})
	if e != nil {
		t.Fatal(e)
	}
	foreign, e = service.AddSubtask(ctx, other, foreign.ID, 1, tasks.SubtaskInput{Title: "Foreign child", Estimated: 5})
	if e != nil {
		t.Fatal(e)
	}
	foreignChild := foreign.Subtasks[0].ID
	check("GET", "/v1/subtasks/"+foreignChild, "", 0, 404)
	check("PATCH", "/v1/subtasks/"+foreignChild, `{"title":"stolen"}`, 2, 404)
	check("DELETE", "/v1/subtasks/"+foreignChild, "", 2, 404)
	check("GET", "/v1/tasks/"+foreign.ID, "", 0, 404)
	check("PATCH", "/v1/tasks/"+foreign.ID, `{"title":"stolen"}`, 1, 404)
	check("DELETE", "/v1/tasks/"+foreign.ID, "", 1, 404)
	listed := check("GET", "/v1/tasks?category=study&limit=1&offset=0", "", 0, 200)
	if len(listed["items"].([]any)) != 1 {
		t.Fatal(listed)
	}
	check("GET", "/v1/tasks?user_id="+other, "", 0, 422)
	task = check("POST", path+"/subtasks", `{"title":"Read","estimated_minutes":30}`, 2, 201)
	a := task["subtasks"].([]any)[0].(map[string]any)["id"].(string)
	task = check("POST", path+"/subtasks", fmt.Sprintf(`{"title":"Write","estimated_minutes":45,"position":1,"prerequisite_ids":["%s"]}`, a), 3, 201)
	b := task["subtasks"].([]any)[1].(map[string]any)["id"].(string)
	check("PATCH", "/v1/subtasks/"+a, fmt.Sprintf(`{"prerequisite_ids":["%s"]}`, b), 4, 422)
	check("PATCH", path, `{"status":"done"}`, 4, 422)
	check("GET", path+"/subtasks", "", 0, 200)
	check("GET", "/v1/subtasks/"+a, "", 0, 200)
	check("PATCH", "/v1/subtasks/"+a, `{"status":"done"}`, 4, 200)
	check("PATCH", "/v1/subtasks/"+b, `{"status":"done"}`, 5, 200)
	check("PATCH", path, `{"status":"done"}`, 6, 200)
	check("PATCH", path, `{"status":"active"}`, 7, 200)
	// Two clients read revision 8. Exactly one edit commits, with no lost update.
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for _, title := range []string{"Concurrent A", "Concurrent B"} {
		wg.Add(1)
		go func(title string) {
			defer wg.Done()
			results <- call("PATCH", path, fmt.Sprintf(`{"title":"%s"}`, title), 8, token)
		}(title)
	}
	wg.Wait()
	close(results)
	ok, conflicts := 0, 0
	for r := range results {
		if r.err != nil {
			t.Fatal(r.err)
		}
		switch r.code {
		case 200:
			ok++
		case 409:
			conflicts++
		default:
			t.Fatal(r)
		}
	}
	if ok != 1 || conflicts != 1 {
		t.Fatal(ok, conflicts)
	}
	// Archival must preserve existing history and its foreign keys.
	if _, e = db.Exec(ctx, "INSERT INTO work_logs(user_id,subtask_id,duration_minutes) VALUES($1,$2,15)", owner, a); e != nil {
		t.Fatal(e)
	}
	check("DELETE", "/v1/subtasks/"+a, "", 9, 200)
	check("GET", "/v1/subtasks/"+a, "", 0, 404)
	task = check("GET", path, "", 0, 200)
	subs := task["subtasks"].([]any)
	if len(subs) != 1 || len(subs[0].(map[string]any)["prerequisite_ids"].([]any)) != 0 {
		t.Fatal(task)
	}
	check("DELETE", path, "", 9, 409)
	check("DELETE", path, "", 10, 204)
	check("GET", path, "", 0, 404)
	check("GET", "/v1/subtasks/"+b, "", 0, 404)
	listed = check("GET", "/v1/tasks", "", 0, 200)
	if len(listed["items"].([]any)) != 0 {
		t.Fatal(listed)
	}
	archived := check("GET", "/v1/tasks/archived?category=study", "", 0, 200)["items"].([]any)
	if len(archived) != 1 {
		t.Fatal(archived)
	}
	check("POST", path+"/restore", "", 10, 409)
	check("POST", path+"/restore", "", 11, 204)
	check("GET", "/v1/subtasks/"+b, "", 0, 200)
	check("GET", "/v1/subtasks/"+a, "", 0, 404)
	check("POST", path+"/discard", "", 12, 204)
	check("POST", path+"/restore", "", 13, 404)
	check("GET", path, "", 0, 404)
	if len(check("GET", "/v1/tasks/archived?category=study", "", 0, 200)["items"].([]any)) != 0 {
		t.Fatal("discarded task in archive")
	}
	var count int
	if e = db.QueryRow(ctx, "SELECT count(*) FROM work_logs WHERE subtask_id=$1", a).Scan(&count); e != nil || count != 1 {
		t.Fatal("lost history", count, e)
	}
}
