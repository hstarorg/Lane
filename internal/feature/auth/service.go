package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/errs"
	"github.com/uptrace/bun"
)

const (
	SessionTTL     = 7 * 24 * time.Hour
	minUsernameLen = 2
	maxUsernameLen = 32
	minPasswordLen = 8
	maxPasswordLen = 128
)

// Fixed dummy Argon2id hash used when username is missing to equalize login timing.
const dummyPasswordHash = "$argon2id$v=19$m=65536,t=3,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

const revokedSessionTombstoneTTL = 2 * time.Minute

type revokedSessionRef struct {
	ID        int64
	TokenHash string
}

type Service struct {
	db      *bun.DB
	onKicks []func(sessionID int64)

	reqMu      sync.Mutex
	nextReqID  uint64
	activeReqs map[string]map[uint64]context.CancelFunc
	revoked    map[string]time.Time
}

func NewService(database *bun.DB) *Service {
	return &Service{
		db:         database,
		activeReqs: make(map[string]map[uint64]context.CancelFunc),
		revoked:    make(map[string]time.Time),
	}
}

// TrackRequest binds an in-flight authenticated HTTP request context to the unique session
// tokenHash so session revocation or password change cancels it immediately without colliding
// when SQLite reuses deleted session row IDs.
func (s *Service) TrackRequest(tokenHash string, cancel context.CancelFunc) (func(), bool) {
	now := time.Now()
	s.reqMu.Lock()
	for hash, ts := range s.revoked {
		if now.Sub(ts) > revokedSessionTombstoneTTL {
			delete(s.revoked, hash)
		}
	}
	if _, kicked := s.revoked[tokenHash]; kicked {
		s.reqMu.Unlock()
		return nil, false
	}
	s.nextReqID++
	reqID := s.nextReqID
	if s.activeReqs[tokenHash] == nil {
		s.activeReqs[tokenHash] = make(map[uint64]context.CancelFunc)
	}
	s.activeReqs[tokenHash][reqID] = cancel
	s.reqMu.Unlock()

	return func() {
		s.reqMu.Lock()
		if group, ok := s.activeReqs[tokenHash]; ok {
			delete(group, reqID)
			if len(group) == 0 {
				delete(s.activeReqs, tokenHash)
			}
		}
		s.reqMu.Unlock()
	}, true
}

func (s *Service) IsSessionRevoked(tokenHash string) bool {
	s.reqMu.Lock()
	_, kicked := s.revoked[tokenHash]
	s.reqMu.Unlock()
	return kicked
}

// SetSessionKickHook registers a callback invoked whenever a session is revoked
// so live SSE streams tied to that session can be terminated immediately.
func (s *Service) SetSessionKickHook(fn func(sessionID int64)) {
	if fn != nil {
		s.onKicks = append(s.onKicks, fn)
	}
}

func (s *Service) notifyKick(refs ...revokedSessionRef) {
	now := time.Now()
	var toCancel []context.CancelFunc
	s.reqMu.Lock()
	for _, ref := range refs {
		if ref.TokenHash == "" {
			continue
		}
		s.revoked[ref.TokenHash] = now
		if group, ok := s.activeReqs[ref.TokenHash]; ok {
			for _, cancel := range group {
				toCancel = append(toCancel, cancel)
			}
			delete(s.activeReqs, ref.TokenHash)
		}
	}
	s.reqMu.Unlock()

	for _, cancel := range toCancel {
		cancel()
	}
	for _, fn := range s.onKicks {
		for _, ref := range refs {
			if ref.ID != 0 {
				fn(ref.ID)
			}
		}
	}
}

func (s *Service) Initialized(ctx context.Context) (bool, error) {
	exists, err := s.db.NewSelect().Model((*db.User)(nil)).Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("check initialized: %w", err)
	}
	return exists, nil
}

func (s *Service) Setup(ctx context.Context, username, password string, meta SessionMeta) (*db.User, *db.Session, string, error) {
	cleanUser, err := validateUsername(username)
	if err != nil {
		return nil, nil, "", err
	}
	if err := validatePassword(password); err != nil {
		return nil, nil, "", err
	}

	// Fast-fail before paying Argon2id cost when already initialized.
	if initialized, err := s.Initialized(ctx); err != nil {
		return nil, nil, "", err
	} else if initialized {
		return nil, nil, "", errs.Conflict("instance is already initialized")
	}

	pwHash, err := crypto.HashPassword(ctx, password)
	if err != nil {
		if errors.Is(err, crypto.ErrPasswordBusy) {
			return nil, nil, "", errs.TooManyRequests("authentication service is busy, please try again shortly")
		}
		return nil, nil, "", fmt.Errorf("hash password: %w", err)
	}

	rawToken := rand.Text()
	tokenHash := hashToken(rawToken)
	now := time.Now().UTC()

	user := &db.User{
		Username:     cleanUser,
		PasswordHash: pwHash,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	var session *db.Session

	err = s.db.RunInTx(ctx, &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
		exists, err := tx.NewSelect().Model((*db.User)(nil)).Exists(ctx)
		if err != nil {
			return fmt.Errorf("check users in tx: %w", err)
		}
		if exists {
			return errs.Conflict("instance is already initialized")
		}
		if _, err := tx.NewInsert().Model(user).Exec(ctx); err != nil {
			wrapped := db.WrapErr(err)
			var appErr *errs.Error
			if errors.As(wrapped, &appErr) && appErr.HTTPStatus == 409 {
				return errs.Conflict("instance is already initialized")
			}
			return wrapped
		}
		if meta.LastSeenAt.IsZero() {
			meta.LastSeenAt = now
		}
		uid := user.ID
		session = &db.Session{
			UserID:    &uid,
			TokenHash: tokenHash,
			Data:      meta.toDataMap(),
			ExpiresAt: now.Add(SessionTTL),
			CreatedAt: now,
		}
		if _, err := tx.NewInsert().Model(session).Exec(ctx); err != nil {
			return db.WrapErr(err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, "", err
	}
	return user, session, rawToken, nil
}

func (s *Service) Login(ctx context.Context, username, password, prevToken string, meta SessionMeta) (*db.User, *db.Session, string, error) {
	cleanUser := strings.TrimSpace(username)
	if cleanUser == "" || password == "" || len(password) > maxPasswordLen {
		return nil, nil, "", errs.Unauthorized("invalid username or password")
	}

	user := new(db.User)
	err := s.db.NewSelect().Model(user).Where("username = ?", cleanUser).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			if _, vErr := crypto.VerifyPassword(ctx, password, dummyPasswordHash); errors.Is(vErr, crypto.ErrPasswordBusy) {
				return nil, nil, "", errs.TooManyRequests("authentication service is busy, please try again shortly")
			}
			return nil, nil, "", errs.Unauthorized("invalid username or password")
		}
		return nil, nil, "", fmt.Errorf("query user: %w", err)
	}

	ok, err := crypto.VerifyPassword(ctx, password, user.PasswordHash)
	if err != nil {
		if errors.Is(err, crypto.ErrPasswordBusy) {
			return nil, nil, "", errs.TooManyRequests("authentication service is busy, please try again shortly")
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, nil, "", err
		}
		return nil, nil, "", errs.Unauthorized("invalid username or password")
	}
	if !ok {
		return nil, nil, "", errs.Unauthorized("invalid username or password")
	}

	rawToken := rand.Text()
	tokenHash := hashToken(rawToken)
	now := time.Now().UTC()
	if meta.LastSeenAt.IsZero() {
		meta.LastSeenAt = now
	}
	uid := user.ID
	session := &db.Session{
		UserID:    &uid,
		TokenHash: tokenHash,
		Data:      meta.toDataMap(),
		ExpiresAt: now.Add(SessionTTL),
		CreatedAt: now,
	}

	var rotatedPrev *revokedSessionRef
	err = s.db.RunInTx(ctx, &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
		// CAS guard: reject issuing a session if password was changed while Argon2id verified the old password.
		stillMatches, err := tx.NewSelect().
			Model((*db.User)(nil)).
			Where("id = ? AND password_hash = ?", user.ID, user.PasswordHash).
			Exists(ctx)
		if err != nil {
			return fmt.Errorf("verify password version: %w", err)
		}
		if !stillMatches {
			return errs.Unauthorized("invalid username or password")
		}
		if prevToken != "" {
			prevHash := hashToken(prevToken)
			var prev db.Session
			if err := tx.NewSelect().Model(&prev).Column("id").Where("token_hash = ?", prevHash).Scan(ctx); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("lookup previous session: %w", err)
			}
			if _, err := tx.NewDelete().Model((*db.Session)(nil)).Where("token_hash = ?", prevHash).Exec(ctx); err != nil {
				return fmt.Errorf("delete previous session: %w", err)
			}
			rotatedPrev = &revokedSessionRef{ID: prev.ID, TokenHash: prevHash}
		}
		if _, err := tx.NewInsert().Model(session).Exec(ctx); err != nil {
			return db.WrapErr(err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, "", err
	}
	if rotatedPrev != nil {
		s.notifyKick(*rotatedPrev)
	}
	return user, session, rawToken, nil
}

func (s *Service) Authenticate(ctx context.Context, rawToken string) (*db.Session, *db.User, error) {
	if rawToken == "" {
		return nil, nil, errs.Unauthorized("authentication required")
	}

	session := new(db.Session)
	err := s.db.NewSelect().
		Model(session).
		Where("token_hash = ?", hashToken(rawToken)).
		Where("user_id IS NOT NULL").
		Where("expires_at > ?", time.Now().UTC()).
		Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, errs.Unauthorized("session is invalid or expired")
		}
		return nil, nil, fmt.Errorf("lookup session: %w", err)
	}

	user := new(db.User)
	err = s.db.NewSelect().Model(user).Where("id = ?", *session.UserID).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, errs.Unauthorized("session is invalid or expired")
		}
		return nil, nil, fmt.Errorf("lookup user: %w", err)
	}
	return session, user, nil
}

func (s *Service) TouchSession(ctx context.Context, session *db.Session, meta SessionMeta) {
	if session == nil || !shouldTouchSession(session.Data, meta) {
		return
	}
	nextData := make(map[string]any, len(session.Data)+6)
	for k, v := range session.Data {
		nextData[k] = v
	}
	for k, v := range meta.toDataMap() {
		nextData[k] = v
	}
	updated := &db.Session{ID: session.ID, Data: nextData}
	if _, err := s.db.NewUpdate().
		Model(updated).
		Column("data").
		WherePK().
		Exec(ctx); err != nil {
		return
	}
	session.Data = nextData
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	tokenHash := hashToken(rawToken)
	var session db.Session
	err := s.db.NewSelect().
		Model(&session).
		Column("id").
		Where("token_hash = ?", tokenHash).
		Scan(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("lookup session for logout: %w", err)
	}
	_, err = s.db.NewDelete().
		Model((*db.Session)(nil)).
		Where("token_hash = ?", tokenHash).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	if session.ID != 0 {
		s.notifyKick(revokedSessionRef{ID: session.ID, TokenHash: tokenHash})
	}
	return nil
}

func (s *Service) ListSessions(ctx context.Context, userID int64) ([]db.Session, error) {
	var sessions []db.Session
	err := s.db.NewSelect().
		Model(&sessions).
		Where("user_id = ?", userID).
		Where("expires_at > ?", time.Now().UTC()).
		OrderExpr("created_at DESC, id DESC").
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	return sessions, nil
}

func (s *Service) RevokeSession(ctx context.Context, userID, sessionID int64) error {
	var session db.Session
	err := s.db.NewSelect().
		Model(&session).
		Column("id", "token_hash").
		Where("id = ? AND user_id = ?", sessionID, userID).
		Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errs.NotFound("session not found")
		}
		return fmt.Errorf("lookup session: %w", err)
	}
	res, err := s.db.NewDelete().
		Model((*db.Session)(nil)).
		Where("id = ? AND user_id = ?", sessionID, userID).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return errs.NotFound("session not found")
	}
	s.notifyKick(revokedSessionRef{ID: session.ID, TokenHash: session.TokenHash})
	return nil
}

func (s *Service) RevokeOtherSessions(ctx context.Context, userID, keepSessionID int64) (int64, error) {
	var sessions []db.Session
	if err := s.db.NewSelect().
		Model(&sessions).
		Column("id", "token_hash").
		Where("user_id = ? AND id <> ?", userID, keepSessionID).
		Scan(ctx); err != nil {
		return 0, fmt.Errorf("list other sessions: %w", err)
	}
	if len(sessions) == 0 {
		return 0, nil
	}
	if _, err := s.db.NewDelete().
		Model((*db.Session)(nil)).
		Where("user_id = ? AND id <> ?", userID, keepSessionID).
		Exec(ctx); err != nil {
		return 0, fmt.Errorf("delete other sessions: %w", err)
	}
	refs := make([]revokedSessionRef, 0, len(sessions))
	for _, sess := range sessions {
		refs = append(refs, revokedSessionRef{ID: sess.ID, TokenHash: sess.TokenHash})
	}
	s.notifyKick(refs...)
	return int64(len(refs)), nil
}

func (s *Service) ChangePassword(ctx context.Context, userID int64, currentPassword, newPassword string) error {
	if currentPassword == "" || len(currentPassword) > maxPasswordLen {
		return errs.BadRequest("current password is incorrect")
	}
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	user := new(db.User)
	if err := s.db.NewSelect().Model(user).Where("id = ?", userID).Scan(ctx); err != nil {
		return db.WrapErr(err)
	}
	ok, err := crypto.VerifyPassword(ctx, currentPassword, user.PasswordHash)
	if err != nil {
		if errors.Is(err, crypto.ErrPasswordBusy) {
			return errs.TooManyRequests("authentication service is busy, please try again shortly")
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return errs.BadRequest("current password is incorrect")
	}
	if !ok {
		return errs.BadRequest("current password is incorrect")
	}
	newHash, err := crypto.HashPassword(ctx, newPassword)
	if err != nil {
		if errors.Is(err, crypto.ErrPasswordBusy) {
			return errs.TooManyRequests("authentication service is busy, please try again shortly")
		}
		return fmt.Errorf("hash new password: %w", err)
	}

	var revokedSessions []db.Session
	now := time.Now().UTC()
	err = s.db.RunInTx(ctx, &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
		res, err := tx.NewUpdate().
			Model((*db.User)(nil)).
			Set("password_hash = ?, updated_at = ?", newHash, now).
			Where("id = ? AND password_hash = ?", userID, user.PasswordHash).
			Exec(ctx)
		if err != nil {
			return fmt.Errorf("update password: %w", err)
		}
		if rows, _ := res.RowsAffected(); rows == 0 {
			return errs.Conflict("password was changed concurrently, please retry")
		}
		if err := tx.NewSelect().
			Model(&revokedSessions).
			Column("id", "token_hash").
			Where("user_id = ?", userID).
			Scan(ctx); err != nil {
			return fmt.Errorf("list sessions to revoke: %w", err)
		}
		if _, err := tx.NewDelete().
			Model((*db.Session)(nil)).
			Where("user_id = ?", userID).
			Exec(ctx); err != nil {
			return fmt.Errorf("clear sessions on password change: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	refs := make([]revokedSessionRef, 0, len(revokedSessions))
	for _, sess := range revokedSessions {
		refs = append(refs, revokedSessionRef{ID: sess.ID, TokenHash: sess.TokenHash})
	}
	s.notifyKick(refs...)
	return nil
}

func validateUsername(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if len(u) < minUsernameLen || len(u) > maxUsernameLen {
		return "", errs.BadRequest("username must be between 2 and 32 characters")
	}
	for _, r := range u {
		isLetter := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		isDigit := r >= '0' && r <= '9'
		isAllowedPunct := r == '.' || r == '_' || r == '-'
		if !isLetter && !isDigit && !isAllowedPunct {
			return "", errs.BadRequest("username may only contain letters, numbers, '.', '_', and '-'")
		}
	}
	return u, nil
}

func validatePassword(password string) error {
	if len(password) < minPasswordLen || len(password) > maxPasswordLen {
		return errs.BadRequest("password must be between 8 and 128 characters")
	}
	return nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
