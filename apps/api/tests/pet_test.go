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
	named, e := svc.Rename(ctx, o, 1, "  Мята  ")
	must(e)
	if named.Name != "Мята" || named.Version != 2 {
		t.Fatal(named)
	}
	if _, e = svc.Rename(ctx, o, 1, "Старое"); !errors.Is(e, pet.ErrConflict) {
		t.Fatal(e)
	}
	if _, e = svc.Rename(ctx, o, 2, "  "); !errors.Is(e, pet.ErrInvalid) {
		t.Fatal(e)
	}
	for i := 0; i < 3; i++ {
		must(db.QueryRow(ctx, "INSERT INTO subtasks(user_id,task_id,title,estimated_minutes,remaining_minutes,status) VALUES($1,$2,'Read',10,0,'done') RETURNING id", o, task).Scan(&sub))
	}
	for _, status := range []string{"active", "done"} {
		_, e := db.Exec(ctx, "UPDATE subtasks SET status=$2 WHERE id=$1", sub, status)
		must(e)
	}
	s, e := svc.Read(ctx, o)
	must(e)
	if s.Streak == nil || s.Streak.Days != 0 {
		t.Fatal(s.Streak)
	}
	for _, offset := range []int{0, 0, 1, 3} {
		_, err := db.Exec(ctx, "INSERT INTO work_logs(user_id,subtask_id,duration_minutes,created_at) VALUES($1,$2,10,((now() at time zone 'UTC')::date-$3::int+time '01:00') at time zone 'UTC')", o, sub, offset)
		must(err)
	}
	s, e = svc.Read(ctx, o)
	must(e)
	if s.Streak.Days != 2 || len(s.Streak.Week) != 7 || !s.Streak.Week[6] || s.Streak.Week[4] {
		t.Fatal(s.Streak)
	}
	if s.Earned != 3 || s.Name != "Мята" {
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
