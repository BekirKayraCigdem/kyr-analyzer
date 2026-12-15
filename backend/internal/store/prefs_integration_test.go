package store

import "testing"

func TestPrefStore_PerUserAndDelete(t *testing.T) {
	conn, ctx := migrated(t)
	s := NewPrefStore(conn)

	want := func(user, wantVal string, wantFound bool, step string) {
		t.Helper()
		v, ok, err := s.Get(ctx, user, "overview")
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if v != wantVal || ok != wantFound {
			t.Fatalf("%s: (%q,%v), beklenen (%q,%v)", step, v, ok, wantVal, wantFound)
		}
	}
	put := func(user, val string) {
		t.Helper()
		if err := s.Put(ctx, user, "overview", val); err != nil {
			t.Fatal(err)
		}
	}

	put("a", "A1")
	put("b", "B1")
	want("a", "A1", true, "adım 2")

	put("a", "A2")
	want("a", "A2", true, "adım 3")

	if err := s.Delete(ctx, "a", "overview"); err != nil {
		t.Fatal(err)
	}
	want("a", "", false, "adım 4 a")
	want("b", "B1", true, "adım 4 b")

	put("a", "A3")
	want("a", "A3", true, "adım 5 put")
	if err := s.DeleteUser(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	want("a", "", false, "adım 5 deleteuser")
	want("b", "B1", true, "adım 5 b")

	put("a", "A4")
	want("a", "A4", true, "adım 6")
}

func TestPrefStore_Missing(t *testing.T) {
	conn, ctx := migrated(t)
	v, ok, err := NewPrefStore(conn).Get(ctx, "yok", "overview")
	if err != nil || ok || v != "" {
		t.Fatalf("(%q,%v,%v)", v, ok, err)
	}
}
