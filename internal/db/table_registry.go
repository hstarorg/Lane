package db

import (
	"time"

	"github.com/uptrace/bun"
)

type Registry struct {
	bun.BaseModel `bun:"table:registries,alias:reg"`

	ID                int64     `bun:"id,pk,autoincrement"`
	Server            string    `bun:"server,notnull"`
	Username          string    `bun:"username,notnull,default:''"`
	PasswordEncrypted string    `bun:"password_encrypted,notnull,default:''"`
	CreatedAt         time.Time `bun:"created_at,notnull"`
	UpdatedAt         time.Time `bun:"updated_at,notnull"`
}
