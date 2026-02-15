package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type SQLiteStore struct {
	db  *sql.DB
	ttl time.Duration
}

func NewSQLiteStore(path string, ttl time.Duration) (*SQLiteStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("mkdir data dir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if err := initSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &SQLiteStore{db: db, ttl: ttl}, nil
}

func (s *SQLiteStore) Enabled() bool { return true }

func (s *SQLiteStore) SaveSpec(ctx context.Context, id, name, version, title string, raw []byte) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO specs (id, name, version, title, raw, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  name=excluded.name,
  version=excluded.version,
  title=excluded.title,
  raw=excluded.raw`, id, name, version, title, string(raw), time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("save spec: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListSpecs(ctx context.Context, limit int) ([]Spec, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, version, title, created_at
FROM specs
ORDER BY created_at DESC
LIMIT ?
`, limit)
	if err != nil {
		return nil, fmt.Errorf("list specs: %w", err)
	}
	defer rows.Close()

	out := make([]Spec, 0)
	for rows.Next() {
		var (
			sp           Spec
			createdAtRaw string
		)
		if err := rows.Scan(&sp.ID, &sp.Name, &sp.Version, &sp.Title, &createdAtRaw); err != nil {
			return nil, err
		}
		if t, err := time.Parse(time.RFC3339, createdAtRaw); err == nil {
			sp.CreatedAt = t
		}
		out = append(out, sp)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *SQLiteStore) GetSpecRaw(ctx context.Context, id string) (Spec, []byte, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, version, title, raw, created_at
FROM specs
WHERE id = ?
`, id)
	if err != nil {
		return Spec{}, nil, fmt.Errorf("get spec: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return Spec{}, nil, ErrNotFound
	}
	var (
		sp           Spec
		raw          string
		createdAtRaw string
	)
	if err := rows.Scan(&sp.ID, &sp.Name, &sp.Version, &sp.Title, &raw, &createdAtRaw); err != nil {
		return Spec{}, nil, err
	}
	if t, err := time.Parse(time.RFC3339, createdAtRaw); err == nil {
		sp.CreatedAt = t
	}
	return sp, []byte(raw), nil
}

func (s *SQLiteStore) SaveJob(ctx context.Context, job Job, payloads []string) error {
	if job.ID == "" {
		job.ID = newID()
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = time.Now().UTC()
	}
	warningsJSON, _ := json.Marshal(job.Warnings)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	_, err = tx.ExecContext(ctx, `
INSERT INTO jobs (id, spec_id, operation_id, method, path, count, seed, strict, warnings, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, job.ID, job.SpecID, job.OperationID, job.Method, job.Path, job.Count, job.Seed, boolToInt(job.Strict), string(warningsJSON), job.CreatedAt.Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("insert job: %w", err)
	}

	for i, payload := range payloads {
		_, err = tx.ExecContext(ctx, `
INSERT INTO payloads (job_id, idx, payload, created_at)
VALUES (?, ?, ?, ?)
`, job.ID, i, payload, time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			return fmt.Errorf("insert payload: %w", err)
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListJobs(ctx context.Context, limit int) ([]Job, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, spec_id, operation_id, method, path, count, seed, strict, warnings, created_at
FROM jobs
ORDER BY created_at DESC
LIMIT ?
`, limit)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()

	out := make([]Job, 0)
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, job)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *SQLiteStore) GetJob(ctx context.Context, id string) (Job, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, spec_id, operation_id, method, path, count, seed, strict, warnings, created_at
FROM jobs
WHERE id = ?
`, id)
	if err != nil {
		return Job{}, fmt.Errorf("get job: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return Job{}, ErrNotFound
	}
	job, err := scanJob(rows)
	if err != nil {
		return Job{}, err
	}
	return job, nil
}

func (s *SQLiteStore) GetPayloads(ctx context.Context, jobID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT payload
FROM payloads
WHERE job_id = ?
ORDER BY idx ASC
`, jobID)
	if err != nil {
		return nil, fmt.Errorf("get payloads: %w", err)
	}
	defer rows.Close()

	payloads := make([]string, 0)
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		payloads = append(payloads, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(payloads) == 0 {
		_, err := s.GetJob(ctx, jobID)
		if errors.Is(err, ErrNotFound) {
			return nil, ErrNotFound
		}
	}
	return payloads, nil
}

func (s *SQLiteStore) DeleteJob(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	_, err = tx.ExecContext(ctx, `DELETE FROM payloads WHERE job_id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete payloads: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM jobs WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete job: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (s *SQLiteStore) CleanupExpired(ctx context.Context) error {
	threshold := time.Now().UTC().Add(-s.ttl).Format(time.RFC3339)
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM jobs WHERE created_at < ?`, threshold)
	if err != nil {
		return fmt.Errorf("query expired jobs: %w", err)
	}
	defer rows.Close()

	expiredIDs := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		expiredIDs = append(expiredIDs, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, id := range expiredIDs {
		if err := s.DeleteJob(ctx, id); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

func (s *SQLiteStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func initSchema(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS specs (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  version TEXT NOT NULL,
  title TEXT NOT NULL,
  raw TEXT NOT NULL,
  created_at TEXT NOT NULL
);`,
		`CREATE TABLE IF NOT EXISTS jobs (
  id TEXT PRIMARY KEY,
  spec_id TEXT NOT NULL,
  operation_id TEXT,
  method TEXT,
  path TEXT,
  count INTEGER NOT NULL,
  seed INTEGER NOT NULL,
  strict INTEGER NOT NULL,
  warnings TEXT NOT NULL,
  created_at TEXT NOT NULL
);`,
		`CREATE TABLE IF NOT EXISTS payloads (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_id TEXT NOT NULL,
  idx INTEGER NOT NULL,
  payload TEXT NOT NULL,
  created_at TEXT NOT NULL,
  FOREIGN KEY(job_id) REFERENCES jobs(id) ON DELETE CASCADE
);`,
		`CREATE INDEX IF NOT EXISTS idx_jobs_created_at ON jobs(created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_payloads_job_idx ON payloads(job_id, idx);`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("init schema: %w", err)
		}
	}
	return nil
}

func scanJob(rows *sql.Rows) (Job, error) {
	var (
		job          Job
		warningsJSON string
		strictInt    int
		createdAtRaw string
	)
	if err := rows.Scan(&job.ID, &job.SpecID, &job.OperationID, &job.Method, &job.Path, &job.Count, &job.Seed, &strictInt, &warningsJSON, &createdAtRaw); err != nil {
		return Job{}, err
	}
	job.Strict = strictInt == 1
	_ = json.Unmarshal([]byte(warningsJSON), &job.Warnings)
	if t, err := time.Parse(time.RFC3339, createdAtRaw); err == nil {
		job.CreatedAt = t
	}
	return job, nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
