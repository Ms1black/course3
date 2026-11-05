package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestTaskPatchPresence(t *testing.T) {
	var p taskPatchInput
	if e := json.Unmarshal([]byte(`{"title":"Renamed","priority":0,"due_at":null}`), &p); e != nil {
		t.Fatal(e)
	}
	if p.Title.ptr() == nil || p.Priority.ptr() == nil || p.Description.ptr() != nil {
		t.Fatal("presence lost")
	}
	d, set, e := due(p.DueAt)
	if e != nil || !set || d != nil {
		t.Fatal("cannot clear deadline")
	}
	for _, body := range []string{`{"title":null}`, `{"priority":null}`, `{"status":null}`} {
		if e = json.Unmarshal([]byte(body), &taskPatchInput{}); e == nil {
			t.Fatal("null accepted", body)
		}
	}
	r := httptest.NewRequest("PATCH", "/", nil)
	for _, v := range []string{"", "1", "*", `W/"1"`, `"-1"`, `"0"`, `"1","2"`} {
		r.Header.Set("If-Match", v)
		if _, e = revision(r); e == nil {
			t.Fatal(v)
		}
	}
	r.Header.Set("If-Match", `"12"`)
	if n, e := revision(r); e != nil || n != 12 {
		t.Fatal(n, e)
	}
}
