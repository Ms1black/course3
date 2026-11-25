package tests

import (
	"context"
	"course3/apps/api/internal/pet"
	pg "course3/apps/api/internal/pet/postgres"
	"errors"
	"testing"
)

func TestPetRewards(t *testing.T) {
	db := database(t)
	ctx := context.Background()
	svc := pet.New(pg.Repository{DB: db})
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	var o, task, sub string
	must(db.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES('pet@example.test','fixture') RETURNING id").Scan(&o))
	must(db.QueryRow(ctx, "INSERT INTO tasks(user_id,title) VALUES($1,'Study') RETURNING id", o).Scan(&task))
	for i := 0; i < 3; i++ {
		must(db.QueryRow(ctx, "INSERT INTO subtasks(user_id,task_id,title,estimated_minutes,remaining_minutes,status) VALUES($1,$2,'Read',10,0,'done') RETURNING id", o, task).Scan(&sub))
	}
	for _, status := range []string{"active", "done"} {
		_, e := db.Exec(ctx, "UPDATE subtasks SET status=$2 WHERE id=$1", sub, status)
		must(e)
	}
	s, e := svc.Read(ctx, o)
	must(e)
	if s.Earned != 3 {
		t.Fatal(s)
	}
	if _, e = svc.Act(ctx, o, s.Version, "wear", "crown"); !errors.Is(e, pet.ErrConflict) {
		t.Fatal(e)
	}
	s, e = svc.Act(ctx, o, s.Version, "wear", "scarf")
	must(e)
	if s.Outfit != "scarf" {
		t.Fatal(s)
	}
	v := s.Version
	s, e = svc.Act(ctx, o, v, "feed", "")
	must(e)
	if s.Fed != 1 {
		t.Fatal(s)
	}
	if _, e = svc.Act(ctx, o, v, "feed", ""); !errors.Is(e, pet.ErrConflict) {
		t.Fatal(e)
	}
	other, e := svc.Read(ctx, "00000000-0000-0000-0000-000000000000")
	must(e)
	if other.Earned != 0 {
		t.Fatal(other)
	}
}
