package store

import (
	"context"
	"time"
)

type Job struct {
	ID          string    `json:"id"`
	SpecID      string    `json:"specId"`
	OperationID string    `json:"operationId"`
	Method      string    `json:"method"`
	Path        string    `json:"path"`
	Count       int       `json:"count"`
	Seed        int64     `json:"seed"`
	Strict      bool      `json:"strict"`
	Warnings    []string  `json:"warnings"`
	CreatedAt   time.Time `json:"createdAt"`
}

type JobWithPayloads struct {
	Job      Job      `json:"job"`
	Payloads []string `json:"payloads"`
}

type Store interface {
	Enabled() bool
	SaveSpec(ctx context.Context, id, name, version, title string, raw []byte) error
	SaveJob(ctx context.Context, job Job, payloads []string) error
	ListJobs(ctx context.Context, limit int) ([]Job, error)
	GetJob(ctx context.Context, id string) (Job, error)
	GetPayloads(ctx context.Context, jobID string) ([]string, error)
	DeleteJob(ctx context.Context, id string) error
	CleanupExpired(ctx context.Context) error
	Close() error
}

type NoopStore struct{}

func (NoopStore) Enabled() bool { return false }
func (NoopStore) SaveSpec(context.Context, string, string, string, string, []byte) error {
	return nil
}
func (NoopStore) SaveJob(context.Context, Job, []string) error { return nil }
func (NoopStore) ListJobs(context.Context, int) ([]Job, error) { return []Job{}, nil }
func (NoopStore) GetJob(context.Context, string) (Job, error)  { return Job{}, ErrNotFound }
func (NoopStore) GetPayloads(context.Context, string) ([]string, error) {
	return []string{}, nil
}
func (NoopStore) DeleteJob(context.Context, string) error { return nil }
func (NoopStore) CleanupExpired(context.Context) error    { return nil }
func (NoopStore) Close() error                            { return nil }
