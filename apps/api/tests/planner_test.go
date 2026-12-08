package tests

import (
	"context"
	cal "course3/apps/api/internal/calendar"
	syncpg "course3/apps/api/internal/calendar/postgres"
	p "course3/apps/api/internal/planner"
	pg "course3/apps/api/internal/planner/postgres"
	"errors"
	"testing"
	"time"
)

func TestPlannerRevisionLifecycle(t *testing.T) {
	db := database(t)
	c := context.Background()
	repo := pg.Repository{DB: db}
	var o, task string
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(db.QueryRow(c, `INSERT INTO users(email,password_hash) VALUES('planner@local','fixture') RETURNING id::text`).Scan(&o))
	must(db.QueryRow(c, `INSERT INTO tasks(user_id,title) VALUES($1,'plan') RETURNING id::text`, o).Scan(&task))
	exec := func(query string, args ...any) { t.Helper(); _, e := db.Exec(c, query, args...); must(e) }
	exec(`INSERT INTO subtasks(user_id,task_id,title,estimated_minutes,remaining_minutes) VALUES($1,$2,'study',30,30)`, o, task)
	exec(`INSERT INTO user_preferences(user_id,timezone,day_max_minutes,buffer_minutes) VALUES($1,'UTC',60,5)`, o)
	exec(`INSERT INTO availability_rules(user_id,recurrence_rule,start_local,end_local,timezone,type) VALUES($1,'[0,1,2,3,4,5,6]','00:00','23:59','UTC','available')`, o)
	exec(`INSERT INTO busy_blocks(user_id,type,start_at,end_at) VALUES($1,'busy',now()-interval '1 hour',(date_trunc('day',now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC') + interval '1 day')`, o)
	v, e := repo.Create(c, o, "one", p.Request{})
	must(e)
	if len(v.Blocks) != 1 {
		t.Fatal(v)
	}
	same, e := repo.Create(c, o, "one", p.Request{})
	must(e)
	if same.ID != v.ID {
		t.Fatal(same)
	}
	stale, e := repo.Create(c, o, "two", p.Request{})
	must(e)
	ch := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := repo.Approve(c, o, v.ID); ch <- err }()
	}
	must(<-ch)
	must(<-ch)
	if _, e = repo.Approve(c, o, stale.ID); !errors.Is(e, p.ErrConflict) {
		t.Fatal(e)
	}
	calendar := syncpg.Repository{DB: db}
	events, err := calendar.Manifest(c, o, v.ID)
	must(err)
	if len(events) != 1 || events[0].Remove {
		t.Fatal(events)
	}
	if _, err = calendar.Manifest(c, "00000000-0000-0000-0000-000000000000", v.ID); !errors.Is(err, cal.ErrConflict) {
		t.Fatal("foreign export", err)
	}
	result := []cal.Result{{Block: events[0].Block, Status: "synced", Event: "fixture-event", Calendar: "fixture-calendar"}}
	must(calendar.Record(c, o, v.ID, result))
	must(calendar.Record(c, o, v.ID, result))
	q := p.Request{Disruption: &p.Period{Start: v.Blocks[0].Start, End: v.Blocks[0].End.Add(time.Hour)}}
	change, e := repo.Create(c, o, "change", q)
	must(e)
	if len(change.Removed) != 1 || len(change.Added) != 1 {
		t.Fatal(change)
	}
	current, e := repo.Get(c, o, "")
	must(e)
	if current.ID != v.ID {
		t.Fatal(current)
	}
	_, e = repo.Approve(c, o, change.ID)
	must(e)
	current, e = repo.Get(c, o, "")
	must(e)
	if current.ID != change.ID {
		t.Fatal(current)
	}
	if _, err = calendar.Manifest(c, o, v.ID); !errors.Is(err, cal.ErrConflict) {
		t.Fatal("stale export", err)
	}
	events, err = calendar.Manifest(c, o, change.ID)
	must(err)
	if len(events) != 2 {
		t.Fatal(events)
	}
	for _, event := range events {
		if event.Remove {
			must(calendar.Record(c, o, change.ID, []cal.Result{{Block: event.Block, Status: "removed"}}))
		}
	}
	old, e := repo.Get(c, o, v.ID)
	must(e)
	if !old.Blocks[0].Start.Equal(v.Blocks[0].Start) {
		t.Fatal(old)
	}
	var n int
	must(db.QueryRow(c, `SELECT count(*) FROM schedule_blocks WHERE user_id=$1`, o).Scan(&n))
	if n != 2 {
		t.Fatal(n)
	}
	if _, e = repo.Get(c, "00000000-0000-0000-0000-000000000000", v.ID); !errors.Is(e, p.ErrMissing) {
		t.Fatal(e)
	}
	events, err = calendar.Manifest(c, o, change.ID)
	must(err)
	if len(events) != 1 || events[0].Remove {
		t.Fatal(events)
	}
	block := events[0].Block
	must(calendar.Record(c, o, change.ID, []cal.Result{
		{Block: block, Status: "synced", Event: "completed-event", Calendar: "fixture-calendar"},
	}))
	exec(`UPDATE subtasks SET status='done',remaining_minutes=0 WHERE user_id=$1 AND task_id=$2`, o, task)
	events, err = calendar.Manifest(c, o, change.ID)
	must(err)
	if len(events) != 1 || !events[0].Remove || events[0].Identifier != "completed-event" {
		t.Fatal(events)
	}
	must(calendar.Record(c, o, change.ID, []cal.Result{{Block: block, Status: "removed"}}))
	events, err = calendar.Manifest(c, o, change.ID)
	must(err)
	if events == nil || len(events) != 0 {
		t.Fatal(events)
	}
}
