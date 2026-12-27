package db

import (
	"time"

	"github.com/uptrace/bun"
)

type User struct {
	bun.BaseModel `bun:"table:users,alias:u"`

	ID           int64     `bun:"id,pk,autoincrement"`
	Username     string    `bun:"username,notnull"`
	PasswordHash string    `bun:"password_hash,notnull"`
	CreatedAt    time.Time `bun:"created_at,notnull"`
	UpdatedAt    time.Time `bun:"updated_at,notnull"`
}

type Session struct {
	bun.BaseModel `bun:"table:sessions,alias:s"`

	ID        int64          `bun:"id,pk,autoincrement"`
	UserID    *int64         `bun:"user_id"`
	TokenHash string         `bun:"token_hash,notnull"`
	Data      map[string]any `bun:"data,type:jsonb,notnull,default:'{}'"`
	ExpiresAt time.Time      `bun:"expires_at,notnull"`
	CreatedAt time.Time      `bun:"created_at,notnull"`
}
