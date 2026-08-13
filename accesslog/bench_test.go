package accesslog

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func BenchmarkSQLiteInsert(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "b.db")
	s, err := Open(path)
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Log(Event{
			TS:         time.Now().UTC(),
			Method:     "GET",
			Path:       "/bench",
			Status:     200,
			DurationMs: 1.5,
			ScriptMs:   1.2,
			Bytes:      64,
			ClientIP:   "127.0.0.1",
			Kind:       "cgi:bench",
		})
	}
	// allow flush
	time.Sleep(300 * time.Millisecond)
}

func BenchmarkSummaryQuery(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "b.db")
	s, err := Open(path)
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		s.Log(Event{
			TS: time.Now().UTC(), Method: "GET", Path: "/x", Status: 200,
			DurationMs: 2, ScriptMs: 1.5, Kind: "cgi:x", ClientIP: "1.2.3.4",
		})
	}
	time.Sleep(400 * time.Millisecond)
	_ = s.Close()

	db, err := OpenReadOnly(path)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	opts := ParseWindow("all")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := GetSummary(ctx, db, opts); err != nil {
			b.Fatal(err)
		}
	}
}
