// Package fishbowl provides the agent's two transports to a local Fishbowl
// install: a read-only MySQL client and a transparent REST reverse proxy.
package fishbowl

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/mercurysbook/fishbowl-db-agent/internal/config"
)

// MySQL is a read-only client over the local Fishbowl MySQL server.
type MySQL struct {
	db           *sql.DB
	queryTimeout time.Duration
	maxRows      int
}

// QueryResult is the JSON shape returned by /fishbowl/db/query.
type QueryResult struct {
	Columns   []string        `json:"columns"`
	Rows      [][]interface{} `json:"rows"`
	RowCount  int             `json:"row_count"`
	Truncated bool            `json:"truncated"`
	ElapsedMs int64           `json:"elapsed_ms"`
}

// NewMySQL opens a connection pool. It does not block on connectivity — the
// pool connects lazily and /health reports reachability.
func NewMySQL(c config.MySQLConfig) (*MySQL, error) {
	dsn := mysql.NewConfig()
	dsn.User = c.User
	dsn.Passwd = c.Password
	dsn.Net = "tcp"
	dsn.Addr = fmt.Sprintf("%s:%d", c.Host, c.Port)
	dsn.DBName = c.Database
	dsn.ParseTime = true
	dsn.Loc = time.UTC
	dsn.Timeout = 10 * time.Second // dial timeout
	dsn.Params = map[string]string{"charset": "utf8mb4"}

	db, err := sql.Open("mysql", dsn.FormatDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(c.MaxOpenConns)
	db.SetMaxIdleConns(c.MaxOpenConns)
	db.SetConnMaxLifetime(5 * time.Minute)

	return &MySQL{
		db:           db,
		queryTimeout: time.Duration(c.QueryTimeoutSeconds) * time.Second,
		maxRows:      c.MaxRowsPerQuery,
	}, nil
}

// Close releases the pool.
func (m *MySQL) Close() error { return m.db.Close() }

// Ping checks connectivity within the query timeout.
func (m *MySQL) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, m.queryTimeout)
	defer cancel()
	return m.db.PingContext(ctx)
}

// Query runs a (validated read-only) statement, normalizes values for JSON, and
// enforces the row cap (Truncated) and per-query timeout. The caller is
// responsible for having passed the SQL through server.IsReadOnly first.
func (m *MySQL) Query(ctx context.Context, query string, params []interface{}) (*QueryResult, error) {
	ctx, cancel := context.WithTimeout(ctx, m.queryTimeout)
	defer cancel()

	// JSON numbers arrive as float64; MySQL's prepared-statement protocol rejects a float for
	// LIMIT/OFFSET (Error 1210). Coerce whole-number floats to int64 so `LIMIT ?` etc. work.
	args := make([]interface{}, len(params))
	for i, p := range params {
		if f, ok := p.(float64); ok && !math.IsInf(f, 0) && f == math.Trunc(f) {
			args[i] = int64(f)
		} else {
			args[i] = p
		}
	}

	start := time.Now()
	rows, err := m.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	out := make([][]interface{}, 0, 128)
	truncated := false
	for rows.Next() {
		raw := make([]interface{}, len(cols))
		ptrs := make([]interface{}, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		norm := make([]interface{}, len(cols))
		for i, v := range raw {
			norm[i] = normalize(v)
		}
		out = append(out, norm)
		if len(out) > m.maxRows {
			truncated = true
			out = out[:m.maxRows]
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &QueryResult{
		Columns:   cols,
		Rows:      out,
		RowCount:  len(out),
		Truncated: truncated,
		ElapsedMs: time.Since(start).Milliseconds(),
	}, nil
}

// normalize converts driver values to JSON-friendly forms: []byte → string,
// time.Time → microsecond timestamp string. Numbers/nil pass through.
func normalize(v interface{}) interface{} {
	switch t := v.(type) {
	case []byte:
		return string(t)
	case time.Time:
		return t.Format("2006-01-02T15:04:05.999999")
	default:
		return t
	}
}
