package db

import (
	"time"

	"github.com/uptrace/bun"
)

type ProjectState string

const (
	ProjectStateInactive  ProjectState = "inactive"
	ProjectStateRunning   ProjectState = "running"
	ProjectStateUnhealthy ProjectState = "unhealthy"
	ProjectStateStopped   ProjectState = "stopped"
)

type Project struct {
	bun.BaseModel `bun:"table:projects,alias:p"`

	ID               int64             `bun:"id,pk,autoincrement"`
	Name             string            `bun:"name,notnull"`
	DisplayName      string            `bun:"display_name,notnull,default:''"`
	Description      string            `bun:"description,notnull,default:''"`
	TargetType       TargetType        `bun:"target_type,notnull"`
	TargetID         *int64            `bun:"target_id"`
	State            ProjectState      `bun:"state,notnull,default:'inactive'"`
	ManifestYAML     string            `bun:"manifest_yaml,notnull,default:''"`
	K8sNamespace     string            `bun:"k8s_namespace,notnull,default:'default'"`
	EnvVars          map[string]string `bun:"env_vars,type:jsonb,notnull,default:'{}'"`
	SecretsEncrypted string            `bun:"secrets_encrypted,notnull,default:''"`
	CurrentReleaseID *int64            `bun:"current_release_id"`
	CurrentTargetID  *int64            `bun:"current_target_id,scanonly"`
	CurrentNamespace string            `bun:"current_namespace,scanonly"`
	CreatedAt        time.Time         `bun:"created_at,notnull"`
	UpdatedAt        time.Time         `bun:"updated_at,notnull"`
	DeletedAt        *time.Time        `bun:"deleted_at"`
}
