package db

import (
	"time"

	"github.com/uptrace/bun"
)

type ReleaseStatus string

const (
	ReleaseStatusPending   ReleaseStatus = "pending"
	ReleaseStatusRunning   ReleaseStatus = "running"
	ReleaseStatusSucceeded ReleaseStatus = "succeeded"
	ReleaseStatusFailed    ReleaseStatus = "failed"
	ReleaseStatusCanceled  ReleaseStatus = "canceled"
)

type StepStatus string

const (
	StepStatusPending   StepStatus = "pending"
	StepStatusRunning   StepStatus = "running"
	StepStatusSucceeded StepStatus = "succeeded"
	StepStatusFailed    StepStatus = "failed"
	StepStatusSkipped   StepStatus = "skipped"
	StepStatusCanceled  StepStatus = "canceled"
)

type Release struct {
	bun.BaseModel `bun:"table:releases,alias:r"`

	ID                   int64             `bun:"id,pk,autoincrement"`
	ProjectID            int64             `bun:"project_id,notnull"`
	TargetID             int64             `bun:"target_id,notnull"`
	Seq                  int64             `bun:"seq,notnull"`
	Version              string            `bun:"version,notnull,default:''"`
	Note                 string            `bun:"note,notnull,default:''"`
	Status               ReleaseStatus     `bun:"status,notnull,default:'pending'"`
	SnapshotManifest     string            `bun:"snapshot_manifest,notnull,default:''"`
	SnapshotK8sNamespace string            `bun:"snapshot_k8s_namespace,notnull,default:'default'"`
	SnapshotEnvVars      map[string]string `bun:"snapshot_env_vars,type:jsonb,notnull,default:'{}'"`
	ErrorMessage         string            `bun:"error_message,notnull,default:''"`
	StartedAt            *time.Time        `bun:"started_at"`
	FinishedAt           *time.Time        `bun:"finished_at"`
	CreatedAt            time.Time         `bun:"created_at,notnull"`
}

type ReleaseStep struct {
	bun.BaseModel `bun:"table:release_steps,alias:rs"`

	ID           int64      `bun:"id,pk,autoincrement"`
	ReleaseID    int64      `bun:"release_id,notnull"`
	StepOrder    int64      `bun:"step_order,notnull"`
	StepKey      string     `bun:"step_key,notnull"`
	StepName     string     `bun:"step_name,notnull"`
	Status       StepStatus `bun:"status,notnull,default:'pending'"`
	ErrorMessage string     `bun:"error_message,notnull,default:''"`
	LogText      string     `bun:"log_text,notnull,default:''"`
	StartedAt    *time.Time `bun:"started_at"`
	FinishedAt   *time.Time `bun:"finished_at"`
	CreatedAt    time.Time  `bun:"created_at,notnull"`
}
