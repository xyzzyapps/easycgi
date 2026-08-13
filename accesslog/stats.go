package accesslog

import (
	"context"
	"database/sql"
	"time"
)

// Summary is high-level dashboard metrics.
type Summary struct {
	Total         int64   `json:"total"`
	Last24h       int64   `json:"last24h"`
	Last1h        int64   `json:"last1h"`
	Error4xx      int64   `json:"error4xx"`
	Error5xx      int64   `json:"error5xx"`
	AvgMs         float64 `json:"avgMs"`
	P95Ms         float64 `json:"p95Ms"`
	AvgScriptMs   float64 `json:"avgScriptMs"`
	P95ScriptMs   float64 `json:"p95ScriptMs"`
	BytesTotal    int64   `json:"bytesTotal"`
	UniqueIPs     int64   `json:"uniqueIPs"`
	UniquePaths   int64   `json:"uniquePaths"`
	CGICount      int64   `json:"cgiCount"`
	Since         string  `json:"since,omitempty"`
	Until         string  `json:"until,omitempty"`
	Window        string  `json:"window,omitempty"`
}

// CountRow is a label + count pair.
type CountRow struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

// SeriesPoint is a time-bucketed count.
type SeriesPoint struct {
	Bucket string `json:"bucket"`
	Count  int64  `json:"count"`
}

// LatencyRow is path + latency stats (request and script).
type LatencyRow struct {
	Path         string  `json:"path"`
	Count        int64   `json:"count"`
	AvgMs        float64 `json:"avgMs"`
	MaxMs        float64 `json:"maxMs"`
	AvgScriptMs  float64 `json:"avgScriptMs"`
	MaxScriptMs  float64 `json:"maxScriptMs"`
}

// QueryOpts filters analytics windows and dimensions.
type QueryOpts struct {
	Since      time.Time
	Until      time.Time
	Limit      int
	Window     string // "1h","24h","7d","all" (informational)
	KindPrefix string // e.g. "cgi:" or "static" or exact "miss"
	PathPrefix string // path LIKE prefix%
	Status     int    // exact status if > 0
	StatusMin  int    // inclusive range if Status==0 and StatusMin>0
	StatusMax  int    // inclusive; default 599 if StatusMin set and StatusMax==0
}

// ParseWindow sets Since from a named window relative to now.
func ParseWindow(w string) QueryOpts {
	now := time.Now().UTC()
	opts := QueryOpts{Until: now, Window: w}
	switch w {
	case "1h":
		opts.Since = now.Add(-1 * time.Hour)
	case "24h":
		opts.Since = now.Add(-24 * time.Hour)
	case "7d":
		opts.Since = now.Add(-7 * 24 * time.Hour)
	case "all", "":
		opts.Since = time.Time{}
		opts.Until = time.Time{}
		opts.Window = "all"
	default:
		opts.Since = now.Add(-24 * time.Hour)
		opts.Window = "24h"
	}
	return opts
}

func (o QueryOpts) limit(def int) int {
	if o.Limit <= 0 {
		return def
	}
	if o.Limit > 100 {
		return 100
	}
	return o.Limit
}

func (o QueryOpts) where(args *[]any) string {
	w := " WHERE 1=1"
	if !o.Since.IsZero() {
		w += " AND ts >= ?"
		*args = append(*args, o.Since.UTC().Format(time.RFC3339Nano))
	}
	if !o.Until.IsZero() {
		w += " AND ts <= ?"
		*args = append(*args, o.Until.UTC().Format(time.RFC3339Nano))
	}
	if o.KindPrefix != "" {
		// exact match for simple kinds; prefix for cgi:
		if o.KindPrefix == "cgi:" || o.KindPrefix == "cgi" {
			w += " AND kind LIKE ?"
			*args = append(*args, "cgi:%")
		} else {
			w += " AND kind = ?"
			*args = append(*args, o.KindPrefix)
		}
	}
	if o.PathPrefix != "" {
		w += " AND path LIKE ?"
		*args = append(*args, o.PathPrefix+"%")
	}
	if o.Status > 0 {
		w += " AND status = ?"
		*args = append(*args, o.Status)
	} else if o.StatusMin > 0 {
		max := o.StatusMax
		if max == 0 {
			max = 599
		}
		w += " AND status >= ? AND status <= ?"
		*args = append(*args, o.StatusMin, max)
	}
	return w
}

// GetSummary computes aggregate stats.
func GetSummary(ctx context.Context, db *sql.DB, opts QueryOpts) (Summary, error) {
	var s Summary
	s.Window = opts.Window
	args := []any{}
	w := opts.where(&args)

	q := `SELECT COUNT(*),
		COALESCE(AVG(duration_ms),0),
		COALESCE(SUM(bytes),0),
		COALESCE(SUM(CASE WHEN status BETWEEN 400 AND 499 THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status >= 500 THEN 1 ELSE 0 END),0),
		COUNT(DISTINCT client_ip),
		COUNT(DISTINCT path),
		MIN(ts), MAX(ts),
		COALESCE(AVG(CASE WHEN script_ms > 0 THEN script_ms END),0),
		COALESCE(SUM(CASE WHEN kind LIKE 'cgi:%' THEN 1 ELSE 0 END),0)
	FROM requests` + w

	var since, until sql.NullString
	err := db.QueryRowContext(ctx, q, args...).Scan(
		&s.Total, &s.AvgMs, &s.BytesTotal, &s.Error4xx, &s.Error5xx,
		&s.UniqueIPs, &s.UniquePaths, &since, &until,
		&s.AvgScriptMs, &s.CGICount,
	)
	if err != nil {
		return s, err
	}
	if since.Valid {
		s.Since = since.String
	}
	if until.Valid {
		s.Until = until.String
	}

	_ = db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM requests WHERE ts >= ?`,
		time.Now().UTC().Add(-24*time.Hour).Format(time.RFC3339Nano),
	).Scan(&s.Last24h)
	_ = db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM requests WHERE ts >= ?`,
		time.Now().UTC().Add(-1*time.Hour).Format(time.RFC3339Nano),
	).Scan(&s.Last1h)

	if s.Total > 0 {
		off := int64(float64(s.Total) * 0.95)
		if off >= s.Total {
			off = s.Total - 1
		}
		_ = db.QueryRowContext(ctx,
			`SELECT duration_ms FROM requests`+w+` ORDER BY duration_ms LIMIT 1 OFFSET ?`,
			append(append([]any{}, args...), off)...,
		).Scan(&s.P95Ms)

		// p95 script among rows with script_ms > 0
		var cgiN int64
		_ = db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM requests`+w+` AND script_ms > 0`, args...,
		).Scan(&cgiN)
		if cgiN > 0 {
			off2 := int64(float64(cgiN) * 0.95)
			if off2 >= cgiN {
				off2 = cgiN - 1
			}
			_ = db.QueryRowContext(ctx,
				`SELECT script_ms FROM requests`+w+` AND script_ms > 0 ORDER BY script_ms LIMIT 1 OFFSET ?`,
				append(append([]any{}, args...), off2)...,
			).Scan(&s.P95ScriptMs)
		}
	}
	return s, nil
}

func TopPaths(ctx context.Context, db *sql.DB, opts QueryOpts) ([]CountRow, error) {
	return topGroup(ctx, db, opts, "path")
}

func TopIPs(ctx context.Context, db *sql.DB, opts QueryOpts) ([]CountRow, error) {
	return topGroup(ctx, db, opts, "client_ip")
}

func StatusBreakdown(ctx context.Context, db *sql.DB, opts QueryOpts) ([]CountRow, error) {
	return topGroup(ctx, db, opts, "CAST(status AS TEXT)")
}

func KindBreakdown(ctx context.Context, db *sql.DB, opts QueryOpts) ([]CountRow, error) {
	return topGroup(ctx, db, opts, "kind")
}

func TopMethods(ctx context.Context, db *sql.DB, opts QueryOpts) ([]CountRow, error) {
	return topGroup(ctx, db, opts, "method")
}

func topGroup(ctx context.Context, db *sql.DB, opts QueryOpts, col string) ([]CountRow, error) {
	args := []any{}
	w := opts.where(&args)
	lim := opts.limit(15)
	q := `SELECT ` + col + ` AS label, COUNT(*) AS c FROM requests` + w +
		` GROUP BY label ORDER BY c DESC LIMIT ?`
	args = append(args, lim)
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CountRow
	for rows.Next() {
		var r CountRow
		var label sql.NullString
		if err := rows.Scan(&label, &r.Count); err != nil {
			return nil, err
		}
		if label.Valid {
			r.Label = label.String
		} else {
			r.Label = "(empty)"
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func RequestsPerHour(ctx context.Context, db *sql.DB, opts QueryOpts) ([]SeriesPoint, error) {
	args := []any{}
	w := opts.where(&args)
	q := `SELECT substr(ts, 1, 13) AS bucket, COUNT(*) FROM requests` + w +
		` GROUP BY bucket ORDER BY bucket DESC LIMIT 168`
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tmp []SeriesPoint
	for rows.Next() {
		var p SeriesPoint
		if err := rows.Scan(&p.Bucket, &p.Count); err != nil {
			return nil, err
		}
		tmp = append(tmp, p)
	}
	for i, j := 0, len(tmp)-1; i < j; i, j = i+1, j-1 {
		tmp[i], tmp[j] = tmp[j], tmp[i]
	}
	return tmp, rows.Err()
}

// SlowestPaths ranks by average script_ms when available, else duration_ms.
func SlowestPaths(ctx context.Context, db *sql.DB, opts QueryOpts) ([]LatencyRow, error) {
	args := []any{}
	w := opts.where(&args)
	lim := opts.limit(15)
	q := `SELECT path, COUNT(*),
		AVG(duration_ms), MAX(duration_ms),
		COALESCE(AVG(CASE WHEN script_ms > 0 THEN script_ms END),0),
		COALESCE(MAX(script_ms),0)
		FROM requests` + w + `
		GROUP BY path HAVING COUNT(*) >= 1
		ORDER BY COALESCE(AVG(CASE WHEN script_ms > 0 THEN script_ms END), AVG(duration_ms)) DESC
		LIMIT ?`
	args = append(args, lim)
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LatencyRow
	for rows.Next() {
		var r LatencyRow
		if err := rows.Scan(&r.Path, &r.Count, &r.AvgMs, &r.MaxMs, &r.AvgScriptMs, &r.MaxScriptMs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Recent returns the latest N requests (optionally filtered).
func Recent(ctx context.Context, db *sql.DB, opts QueryOpts, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	args := []any{}
	w := opts.where(&args)
	args = append(args, limit)
	rows, err := db.QueryContext(ctx, `
SELECT ts, method, path, query, status, duration_ms, COALESCE(script_ms,0), bytes, client_ip, user_agent, kind, host, referer
FROM requests`+w+` ORDER BY id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var ts string
		if err := rows.Scan(&ts, &e.Method, &e.Path, &e.Query, &e.Status, &e.DurationMs, &e.ScriptMs,
			&e.Bytes, &e.ClientIP, &e.UserAgent, &e.Kind, &e.Host, &e.Referer); err != nil {
			return nil, err
		}
		e.TS, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, e)
	}
	return out, rows.Err()
}

// RecentAfter returns events with id > afterID (for polling tail without Store).
func RecentAfter(ctx context.Context, db *sql.DB, afterID int64, limit int) ([]Event, int64, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := db.QueryContext(ctx, `
SELECT id, ts, method, path, query, status, duration_ms, COALESCE(script_ms,0), bytes, client_ip, user_agent, kind, host, referer
FROM requests WHERE id > ? ORDER BY id ASC LIMIT ?`, afterID, limit)
	if err != nil {
		return nil, afterID, err
	}
	defer rows.Close()
	var out []Event
	var maxID = afterID
	for rows.Next() {
		var e Event
		var id int64
		var ts string
		if err := rows.Scan(&id, &ts, &e.Method, &e.Path, &e.Query, &e.Status, &e.DurationMs, &e.ScriptMs,
			&e.Bytes, &e.ClientIP, &e.UserAgent, &e.Kind, &e.Host, &e.Referer); err != nil {
			return nil, maxID, err
		}
		e.TS, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, e)
		if id > maxID {
			maxID = id
		}
	}
	return out, maxID, rows.Err()
}

// MaxID returns the latest request id.
func MaxID(ctx context.Context, db *sql.DB) (int64, error) {
	var id sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT MAX(id) FROM requests`).Scan(&id)
	if err != nil {
		return 0, err
	}
	if !id.Valid {
		return 0, nil
	}
	return id.Int64, nil
}
