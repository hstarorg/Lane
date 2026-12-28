package db

import (
	"time"

	"github.com/uptrace/bun"
)

type TargetType string

const (
	TargetTypeDockerCompose TargetType = "docker_compose"
	TargetTypeKubernetes    TargetType = "kubernetes"
)

type TargetMode string

const (
	TargetModeLocal TargetMode = "local"
	TargetModeAgent TargetMode = "agent"
)

type TargetAgentInfo struct {
	Hostname       string `json:"hostname"`
	OS             string `json:"os"`
	Arch           string `json:"arch"`
	AgentVersion   string `json:"agent_version"`
	RuntimeVersion string `json:"runtime_version"`
	WorkDir        string `json:"work_dir"`
}

type Target struct {
	bun.BaseModel `bun:"table:targets,alias:t"`

	ID         int64           `bun:"id,pk,autoincrement"`
	Name       string          `bun:"name,notnull"`
	TargetType TargetType      `bun:"target_type,notnull"`
	Mode           TargetMode      `bun:"mode,notnull,default:'agent'"`
	TokenHash      string          `bun:"token_hash,notnull,default:''"`
	TokenEncrypted string          `bun:"token_encrypted,notnull,default:''"`
	AgentInfo      TargetAgentInfo `bun:"agent_info,type:jsonb,notnull,default:'{}'"`
	LastSeenAt *time.Time      `bun:"last_seen_at"`
	CreatedAt  time.Time       `bun:"created_at,notnull"`
	UpdatedAt  time.Time       `bun:"updated_at,notnull"`
	DeletedAt  *time.Time      `bun:"deleted_at"`
}
