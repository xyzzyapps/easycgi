// Package accesslog stores and queries HTTP request logs in SQLite.
package accesslog

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Event is one finished HTTP request.
type Event struct {
	TS         time.Time `json:"ts"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	Query      string    `json:"query"`
	Status     int       `json:"status"`
	DurationMs float64   `json:"durationMs"` // total request handling time
	ScriptMs   float64   `json:"scriptMs"`   // CGI/embed child process time (0 if N/A)
	Bytes      int64     `json:"bytes"`
	ClientIP   string    `json:"clientIP"`
	UserAgent  string    `json:"userAgent"`
	Kind       string    `json:"kind"`
	Host       string    `json:"host"`
	Referer    string    `json:"referer"`
}

// Store is an async SQLite access log writer + reader.
type Store struct {
	db   *sql.DB
	path string

	ch   chan Event
	wg   sync.WaitGroup
	once sync.Once

	// live subscribers for SSE (dashboard tail)
	subMu sync.Mutex
	subs  map[chan Event]struct{}
}

// Open creates or opens a SQLite database and starts a background writer.
func Open(path string) (*Store, error) {
	if path == "" {
		return nil, fmt.Errorf("sqlite path is empty")
	}
	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	s := &Store{
		db:   db,
		path: path,
		ch:   make(chan Event, 4096),
		subs: make(map[chan Event]struct{}),
	}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	s.wg.Add(1)
	go s.writer()
	return s, nil
}

func (s *Store) Path() string { return s.path }

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS requests (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  ts          TEXT    NOT NULL,
  method      TEXT    NOT NULL,
  path        TEXT    NOT NULL,
  query       TEXT    NOT NULL DEFAULT '',
  status      INTEGER NOT NULL,
  duration_ms REAL    NOT NULL,
  script_ms   REAL    NOT NULL DEFAULT 0,
  bytes       INTEGER NOT NULL DEFAULT 0,
  client_ip   TEXT    NOT NULL DEFAULT '',
  user_agent  TEXT    NOT NULL DEFAULT '',
  kind        TEXT    NOT NULL DEFAULT '',
  host        TEXT    NOT NULL DEFAULT '',
  referer     TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_requests_ts ON requests(ts);
CREATE INDEX IF NOT EXISTS idx_requests_status ON requests(status);
CREATE INDEX IF NOT EXISTS idx_requests_path ON requests(path);
CREATE INDEX IF NOT EXISTS idx_requests_kind ON requests(kind);
CREATE INDEX IF NOT EXISTS idx_requests_client_ip ON requests(client_ip);
CREATE INDEX IF NOT EXISTS idx_requests_script_ms ON requests(script_ms);
`)
	if err != nil {
		return err
	}
	// Upgrade older DBs missing script_ms
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('requests') WHERE name='script_ms'`).Scan(&n)
	if n == 0 {
		if _, err := s.db.Exec(`ALTER TABLE requests ADD COLUMN script_ms REAL NOT NULL DEFAULT 0`); err != nil {
			return err
		}
		_, _ = s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_requests_script_ms ON requests(script_ms)`)
	}
	return nil
}

// Log enqueues an event (non-blocking).
func (s *Store) Log(e Event) {
	if s == nil {
		return
	}
	if e.TS.IsZero() {
		e.TS = time.Now().UTC()
	}
	select {
	case s.ch <- e:
	default:
		fmt.Fprintf(os.Stderr, "easycgi: sqlite log buffer full, dropping event\n")
	}
}

// Subscribe receives live events (best-effort). Caller must Unsubscribe.
func (s *Store) Subscribe(buf int) chan Event {
	if buf < 1 {
		buf = 32
	}
	ch := make(chan Event, buf)
	if s == nil {
		close(ch)
		return ch
	}
	s.subMu.Lock()
	s.subs[ch] = struct{}{}
	s.subMu.Unlock()
	return ch
}

// Unsubscribe removes a live subscriber.
func (s *Store) Unsubscribe(ch chan Event) {
	if s == nil || ch == nil {
		return
	}
	s.subMu.Lock()
	if _, ok := s.subs[ch]; ok {
		delete(s.subs, ch)
		close(ch)
	}
	s.subMu.Unlock()
}

func (s *Store) broadcast(e Event) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- e:
		default:
			// slow subscriber — drop
		}
	}
}

func (s *Store) writer() {
	defer s.wg.Done()
	const batchMax = 64
	const flushEvery = 200 * time.Millisecond

	batch := make([]Event, 0, batchMax)
	ticker := time.NewTicker(flushEvery)
	defer ticker.Stop()

	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := s.insertBatch(batch); err != nil {
			fmt.Fprintf(os.Stderr, "easycgi: sqlite write: %v\n", err)
		}
		batch = batch[:0]
	}

	for {
		select {
		case e, ok := <-s.ch:
			if !ok {
				flush()
				return
			}
			s.broadcast(e)
			batch = append(batch, e)
			if len(batch) >= batchMax {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (s *Store) insertBatch(batch []Event) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`
INSERT INTO requests (ts, method, path, query, status, duration_ms, script_ms, bytes, client_ip, user_agent, kind, host, referer)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		tx.Rollback()
		return err
	}
	defer stmt.Close()

	for _, e := range batch {
		ts := e.TS.UTC().Format(time.RFC3339Nano)
		if _, err := stmt.Exec(
			ts, e.Method, e.Path, e.Query, e.Status, e.DurationMs, e.ScriptMs, e.Bytes,
			e.ClientIP, e.UserAgent, e.Kind, e.Host, e.Referer,
		); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// Close flushes pending events and closes the DB.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	var err error
	s.once.Do(func() {
		close(s.ch)
		s.wg.Wait()
		s.subMu.Lock()
		for ch := range s.subs {
			close(ch)
		}
		s.subs = nil
		s.subMu.Unlock()
		err = s.db.Close()
	})
	return err
}

// OpenReadOnly opens a DB for dashboard queries.
func OpenReadOnly(path string) (*sql.DB, error) {
	if path == "" {
		return nil, fmt.Errorf("sqlite path is empty")
	}
	dsn := path + "?mode=ro&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetConnMaxLifetime(time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return db, nil
}
