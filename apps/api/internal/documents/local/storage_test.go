package local

import (
	"os"
	"testing"
)

func TestPrivateStorage(t *testing.T) {
	s, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	key := "58cc4df6-9cd1-40fb-ac85-0b3452a7d877"
	if e = s.Put("../escape", []byte("x")); e == nil {
		t.Fatal("traversal accepted")
	}
	if _, e = s.Get("../escape"); e == nil {
		t.Fatal("traversal read")
	}
	if e = s.Put(key, []byte("test")); e != nil {
		t.Fatal(e)
	}
	if e = s.Put(key, []byte("overwrite")); e == nil {
		t.Fatal("overwrite accepted")
	}
	f, e := s.root.Open(key)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	info, _ := f.Stat()
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	if e = s.Delete(key); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Get(key); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
