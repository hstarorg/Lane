package target

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/errs"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/uptrace/bun"
)

var targetNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}[a-z0-9]$|^[a-z0-9]$`)

const (
	touchThrottleInterval = 30 * time.Second
	infoWriteMinInterval  = 5 * time.Second
)

type TargetView struct {
	ID             int64              `json:"id"`
	Name           string             `json:"name"`
	TargetType     db.TargetType      `json:"target_type"`
	Mode           db.TargetMode      `json:"mode"`
	Status         string             `json:"status"` // "online" | "waiting" | "offline"
	IsOnline       bool               `json:"is_online"`
	RuntimeVersion string             `json:"runtime_version"`
	AgentInfo      db.TargetAgentInfo `json:"agent_info"`
	LastSeenAt     *time.Time         `json:"last_seen_at"`
	CreatedAt      time.Time          `json:"created_at"`
}

type Service struct {
	db        *bun.DB
	secretKey []byte
	hub       *provider.AgentHub
	mu        sync.Mutex
	lastTouch map[int64]time.Time
}

func NewService(database *bun.DB, secretKey []byte, hub *provider.AgentHub) *Service {
	return &Service{
		db:        database,
		secretKey: secretKey,
		hub:       hub,
		lastTouch: make(map[int64]time.Time),
	}
}

func (s *Service) EnsureLocalTargets(ctx context.Context) error {
	if info, ok := provider.DetectLocalDocker(ctx); ok {
		if err := s.upsertLocalTarget(ctx, "local-docker", db.TargetTypeDockerCompose, info); err != nil {
			return err
		}
	}
	if info, ok := provider.DetectLocalK8s(); ok {
		if err := s.upsertLocalTarget(ctx, "local-k8s", db.TargetTypeKubernetes, info); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) upsertLocalTarget(ctx context.Context, name string, targetType db.TargetType, info db.TargetAgentInfo) error {
	now := time.Now().UTC()
	existing := new(db.Target)
	err := s.db.NewSelect().
		Model(existing).
		Where("name = ? AND deleted_at IS NULL", name).
		Scan(ctx)
	if err == nil {
		existing.AgentInfo = info
		existing.LastSeenAt = &now
		existing.UpdatedAt = now
		_, err = s.db.NewUpdate().
			Model(existing).
			Column("agent_info", "last_seen_at", "updated_at").
			WherePK().
			Exec(ctx)
		return err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	t := &db.Target{
		Name:       name,
		TargetType: targetType,
		Mode:       db.TargetModeLocal,
		AgentInfo:  info,
		LastSeenAt: &now,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	_, err = s.db.NewInsert().Model(t).Exec(ctx)
	return db.WrapErr(err)
}

func (s *Service) List(ctx context.Context) ([]TargetView, error) {
	var rows []db.Target
	err := s.db.NewSelect().
		Model(&rows).
		Where("deleted_at IS NULL").
		OrderExpr("CASE WHEN mode = 'local' THEN 0 ELSE 1 END, name ASC").
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("list targets: %w", err)
	}
	out := make([]TargetView, 0, len(rows))
	for i := range rows {
		out = append(out, s.toView(&rows[i]))
	}
	return out, nil
}

func (s *Service) Create(ctx context.Context, name string, targetType db.TargetType, serverURL string) (TargetView, string, error) {
	cleanName, err := validateTargetName(name)
	if err != nil {
		return TargetView{}, "", err
	}
	if targetType != db.TargetTypeDockerCompose && targetType != db.TargetTypeKubernetes {
		return TargetView{}, "", errs.BadRequest("target_type must be docker_compose or kubernetes")
	}

	secret, err := generateSecret()
	if err != nil {
		return TargetView{}, "", err
	}
	enc, err := s.encryptToken(serverURL, secret)
	if err != nil {
		return TargetView{}, "", err
	}
	now := time.Now().UTC()
	row := &db.Target{
		Name:           cleanName,
		TargetType:     targetType,
		Mode:           db.TargetModeAgent,
		TokenHash:      hashSecret(secret),
		TokenEncrypted: enc,
		AgentInfo:      db.TargetAgentInfo{},
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if _, err := s.db.NewInsert().Model(row).Exec(ctx); err != nil {
		return TargetView{}, "", db.WrapErr(err)
	}
	s.hub.SetActiveToken(row.ID, row.TokenHash)
	return s.toView(row), encodeAgentToken(serverURL, secret), nil
}

func (s *Service) GetToken(ctx context.Context, id int64, fallbackServerURL string) (TargetView, string, error) {
	row, err := s.getActiveByID(ctx, id)
	if err != nil {
		return TargetView{}, "", err
	}
	if row.Mode == db.TargetModeLocal {
		return TargetView{}, "", errs.Forbidden("built-in local targets do not use agent tokens")
	}
	if row.TokenEncrypted == "" {
		return s.toView(row), "", nil
	}
	dec, err := crypto.DecryptSecrets(s.secretKey, row.TokenEncrypted)
	if err != nil {
		return TargetView{}, "", fmt.Errorf("decrypt agent token: %w", err)
	}
	secret := strings.TrimSpace(dec["secret"])
	if secret == "" {
		return s.toView(row), "", nil
	}
	serverURL := strings.TrimSpace(dec["server_url"])
	if serverURL == "" {
		serverURL = strings.TrimSpace(fallbackServerURL)
	}
	return s.toView(row), encodeAgentToken(serverURL, secret), nil
}

func (s *Service) encryptToken(serverURL, secret string) (string, error) {
	if len(s.secretKey) == 0 {
		return "", nil
	}
	enc, err := crypto.EncryptSecrets(s.secretKey, map[string]string{
		"secret":     secret,
		"server_url": strings.TrimRight(strings.TrimSpace(serverURL), "/"),
	})
	if err != nil {
		return "", fmt.Errorf("encrypt agent token: %w", err)
	}
	return enc, nil
}

func (s *Service) Rename(ctx context.Context, id int64, newName string) (TargetView, error) {
	cleanName, err := validateTargetName(newName)
	if err != nil {
		return TargetView{}, err
	}
	row, err := s.getActiveByID(ctx, id)
	if err != nil {
		return TargetView{}, err
	}
	if row.Mode == db.TargetModeLocal {
		return TargetView{}, errs.Forbidden("built-in local targets cannot be renamed")
	}
	row.Name = cleanName
	row.UpdatedAt = time.Now().UTC()
	if _, err := s.db.NewUpdate().Model(row).Column("name", "updated_at").WherePK().Exec(ctx); err != nil {
		return TargetView{}, db.WrapErr(err)
	}
	return s.toView(row), nil
}

func (s *Service) ResetToken(ctx context.Context, id int64, serverURL string) (TargetView, string, error) {
	row, err := s.getActiveByID(ctx, id)
	if err != nil {
		return TargetView{}, "", err
	}
	if row.Mode == db.TargetModeLocal {
		return TargetView{}, "", errs.Forbidden("built-in local targets do not use agent tokens")
	}

	secret, err := generateSecret()
	if err != nil {
		return TargetView{}, "", err
	}
	enc, err := s.encryptToken(serverURL, secret)
	if err != nil {
		return TargetView{}, "", err
	}
	row.TokenHash = hashSecret(secret)
	row.TokenEncrypted = enc
	row.UpdatedAt = time.Now().UTC()
	if _, err := s.db.NewUpdate().Model(row).Column("token_hash", "token_encrypted", "updated_at").WherePK().Exec(ctx); err != nil {
		return TargetView{}, "", db.WrapErr(err)
	}
	s.hub.RotateToken(row.ID, row.TokenHash)
	return s.toView(row), encodeAgentToken(serverURL, secret), nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	row, err := s.getActiveByID(ctx, id)
	if err != nil {
		return err
	}
	if row.Mode == db.TargetModeLocal {
		return errs.Forbidden("built-in local targets cannot be deleted")
	}

	now := time.Now().UTC()
	res, err := s.db.NewUpdate().
		Model((*db.Target)(nil)).
		Set("deleted_at = ?, updated_at = ?, token_hash = '', token_encrypted = ''", now, now).
		Where("id = ? AND deleted_at IS NULL", id).
		Where("NOT EXISTS (SELECT 1 FROM projects WHERE deleted_at IS NULL AND target_id = ?)", id).
		Where(`NOT EXISTS (SELECT 1 FROM releases r JOIN projects p ON p.id = r.project_id
			WHERE r.target_id = ? AND p.deleted_at IS NULL
			AND (r.id = p.current_release_id OR r.status IN (?, ?)))`, id, db.ReleaseStatusPending, db.ReleaseStatusRunning).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("soft delete target: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return errs.Conflict("cannot delete target while active projects or releases use it")
	}
	s.hub.RevokeTarget(id)
	return nil
}

func (s *Service) AuthenticateAgent(ctx context.Context, secret string) (*db.Target, error) {
	if secret == "" {
		return nil, errs.Unauthorized("agent bearer token required")
	}
	row := new(db.Target)
	err := s.db.NewSelect().
		Model(row).
		Where("token_hash = ? AND mode = ? AND deleted_at IS NULL", hashSecret(secret), db.TargetModeAgent).
		Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errs.Unauthorized("invalid agent token")
		}
		return nil, fmt.Errorf("lookup agent target: %w", err)
	}
	return row, nil
}

func (s *Service) TouchAgent(ctx context.Context, target *db.Target, info *db.TargetAgentInfo) error {
	now := time.Now().UTC()
	infoChanged := info != nil && !info.IsZero() && !info.Equal(target.AgentInfo)

	s.mu.Lock()
	prev := s.lastTouch[target.ID]
	sincePrev := now.Sub(prev)
	needWrite := target.LastSeenAt == nil ||
		(infoChanged && (prev.IsZero() || sincePrev >= infoWriteMinInterval)) ||
		sincePrev >= touchThrottleInterval
	if needWrite {
		s.lastTouch[target.ID] = now
	}
	s.mu.Unlock()

	if !needWrite {
		return nil
	}

	q := s.db.NewUpdate().
		Model((*db.Target)(nil)).
		Set("last_seen_at = ?, updated_at = ?", now, now).
		Where("id = ? AND deleted_at IS NULL", target.ID)
	if infoChanged {
		q = q.Set("agent_info = ?", *info)
	}
	_, err := q.Exec(ctx)
	return err
}

func (s *Service) Hub() *provider.AgentHub {
	return s.hub
}

func (s *Service) getActiveByID(ctx context.Context, id int64) (*db.Target, error) {
	row := new(db.Target)
	err := s.db.NewSelect().
		Model(row).
		Where("id = ? AND deleted_at IS NULL", id).
		Scan(ctx)
	if err != nil {
		return nil, db.WrapErr(err)
	}
	return row, nil
}

func (s *Service) toView(t *db.Target) TargetView {
	isOnline := t.Mode == db.TargetModeLocal || s.hub.IsOnline(t.ID)
	status := "offline"
	if isOnline {
		status = "online"
	} else if t.LastSeenAt == nil {
		status = "waiting"
	}
	return TargetView{
		ID:             t.ID,
		Name:           t.Name,
		TargetType:     t.TargetType,
		Mode:           t.Mode,
		Status:         status,
		IsOnline:       isOnline,
		RuntimeVersion: t.AgentInfo.RuntimeVersion,
		AgentInfo:      t.AgentInfo,
		LastSeenAt:     t.LastSeenAt,
		CreatedAt:      t.CreatedAt,
	}
}

func validateTargetName(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	if !targetNameRe.MatchString(name) {
		return "", errs.BadRequest("target name must use lowercase letters, numbers, and hyphens (1–48 chars)")
	}
	return name, nil
}

func generateSecret() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate agent secret: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func encodeAgentToken(serverURL, secret string) string {
	clean := strings.TrimRight(strings.TrimSpace(serverURL), "/")
	payload, _ := json.Marshal(struct {
		ServerURL string `json:"server_url"`
		Secret    string `json:"secret"`
	}{
		ServerURL: clean,
		Secret:    secret,
	})
	return base64.RawURLEncoding.EncodeToString(payload)
}
