package tests

import (
	"context"
	a "course3/apps/api/internal/availability"
	pg "course3/apps/api/internal/availability/postgres"
	"errors"
	"testing"
	"time"
)

func TestStoredAvailability(t *testing.T) {
	db := database(t)
	ctx := context.Background()
	s := a.New(pg.New(db))
	var owner, other string
	for i, id := range []*string{&owner, &other} {
		email := []string{"availability@example.test", "other@example.test"}[i]
		if e := db.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES($1,'fixture') RETURNING id::text", email).Scan(id); e != nil {
			t.Fatal(e)
		}
	}
	p := a.Preferences{Zone: "Europe/Moscow", Daily: 240, Buffer: 30, Minimum: 5}
	saved, e := s.Save(ctx, owner, p)
	if e != nil || saved.Version != 1 {
		t.Fatal(saved, e)
	}
	if _, e = s.Save(ctx, owner, p); !errors.Is(e, a.ErrConflict) {
		t.Fatal("stale write", e)
	}
	if _, e = s.Preferences(ctx, other); !errors.Is(e, a.ErrMissing) {
		t.Fatal("foreign preferences", e)
	}
	w := a.Weekly{Kind: "available", Zone: "Europe/Moscow", Days: []time.Weekday{time.Monday}, Start: 9 * 60, End: 18 * 60}
	if _, e = s.AddRule(ctx, owner, w); e != nil {
		t.Fatal(e)
	}
	at := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	check := func(owner string, instant time.Time, want bool) {
		t.Helper()
		ok, e := s.Available(ctx, owner, instant)
		if e != nil || ok != want {
			t.Fatal(instant, ok, e)
		}
	}
	check(owner, at, true)
	check(other, at, false)
	w.Kind = "sport"
	w.Start = 12 * 60
	w.End = 13 * 60
	if _, e = s.AddRule(ctx, owner, w); e != nil {
		t.Fatal(e)
	}
	check(owner, at, false)
	check(owner, at.Add(time.Hour), true)
	if _, e = s.AddBlock(ctx, owner, a.Block{Kind: "travel", BusyBlock: a.BusyBlock{Start: at.Add(time.Hour), End: at.Add(2 * time.Hour)}}); e != nil {
		t.Fatal(e)
	}
	check(owner, at.Add(time.Hour), false)
	check(owner, at.Add(2*time.Hour), true)
	if blocks, e := s.Blocks(ctx, other); e != nil || len(blocks) != 0 {
		t.Fatal("foreign block", e)
	}
}
