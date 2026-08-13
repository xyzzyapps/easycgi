package accesslog

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestFiltersKindStatusPathWindow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	events := []Event{
		{TS: now, Method: "GET", Path: "/api/a", Status: 200, DurationMs: 10, ScriptMs: 9, Kind: "cgi:api", ClientIP: "1.1.1.1"},
		{TS: now, Method: "GET", Path: "/api/b", Status: 500, DurationMs: 20, ScriptMs: 18, Kind: "cgi:api", ClientIP: "1.1.1.1"},
		{TS: now, Method: "GET", Path: "/static.html", Status: 200, DurationMs: 1, ScriptMs: 0, Kind: "static", ClientIP: "2.2.2.2"},
		{TS: now, Method: "GET", Path: "/missing", Status: 404, DurationMs: 1, ScriptMs: 0, Kind: "miss", ClientIP: "3.3.3.3"},
	}
	for _, e := range events {
		s.Log(e)
	}
	time.Sleep(400 * time.Millisecond)
	_ = s.Close()

	db, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	sum, err := GetSummary(ctx, db, QueryOpts{KindPrefix: "cgi:"})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Total != 2 {
		t.Fatalf("cgi total=%d", sum.Total)
	}
	if sum.CGICount != 2 {
		t.Fatalf("cgiCount=%d", sum.CGICount)
	}

	sum, err = GetSummary(ctx, db, QueryOpts{StatusMin: 400, StatusMax: 499})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Total != 1 {
		t.Fatalf("4xx total=%d", sum.Total)
	}

	sum, err = GetSummary(ctx, db, QueryOpts{PathPrefix: "/api"})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Total != 2 {
		t.Fatalf("path /api total=%d", sum.Total)
	}

	sum, err = GetSummary(ctx, db, QueryOpts{Status: 500})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Total != 1 {
		t.Fatalf("status 500 total=%d", sum.Total)
	}

	// combined
	rows, err := Recent(ctx, db, QueryOpts{KindPrefix: "static", PathPrefix: "/static"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Kind != "static" {
		t.Fatalf("%+v", rows)
	}

	w := ParseWindow("24h")
	if w.Since.IsZero() {
		t.Fatal("24h since")
	}
	w = ParseWindow("all")
	if !w.Since.IsZero() {
		t.Fatal("all should clear since")
	}
}
