package accesslog

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		s.Log(Event{
			TS:         time.Now().UTC(),
			Method:     "GET",
			Path:       "/hello",
			Status:     200,
			DurationMs: float64(i + 1),
			ScriptMs:   float64(i) + 0.5,
			Bytes:      100,
			ClientIP:   "127.0.0.1",
			Kind:       "cgi:hello",
		})
	}
	// wait for batch flush
	time.Sleep(400 * time.Millisecond)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	sum, err := GetSummary(ctx, db, QueryOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Total != 10 {
		t.Fatalf("total=%d", sum.Total)
	}
	paths, err := TopPaths(ctx, db, QueryOpts{Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 || paths[0].Label != "/hello" {
		t.Fatalf("paths=%v", paths)
	}
	recent, err := Recent(ctx, db, QueryOpts{}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) == 0 {
		t.Fatal("no recent")
	}

	// Filters: kind + path + status
	cgiOnly, err := Recent(ctx, db, QueryOpts{KindPrefix: "cgi:", PathPrefix: "/hel", Status: 200}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(cgiOnly) == 0 {
		t.Fatal("expected filtered rows")
	}
	for _, e := range cgiOnly {
		if e.Status != 200 || e.Path != "/hello" {
			t.Fatalf("bad filter row: %+v", e)
		}
	}
}
