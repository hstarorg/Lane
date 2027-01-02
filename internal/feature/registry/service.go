package registry

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/errs"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/uptrace/bun"
)

type RegistryView struct {
	ID          int64     `json:"id"`
	Server      string    `json:"server"`
	Username    string    `json:"username"`
	HasPassword bool      `json:"has_password"`
	IsInsecure  bool      `json:"is_insecure"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CreateInput struct {
	Server     string
	Username   string
	Password   string
	IsInsecure bool
}

type UpdateInput struct {
	Server     *string
	Username   *string
	Password   *string
	IsInsecure *bool
}

type TestInput struct {
	ID         *int64
	Server     string
	Username   string
	Password   string
	IsInsecure *bool
}

type TestResult struct {
	OK     bool   `json:"ok"`
	Server string `json:"server"`
	Error  string `json:"error,omitempty"`
}

type Service struct {
	db        *bun.DB
	secretKey []byte
}

func NewService(database *bun.DB, secretKey []byte) *Service {
	return &Service{
		db:        database,
		secretKey: secretKey,
	}
}

func (s *Service) List(ctx context.Context) ([]RegistryView, error) {
	var rows []db.Registry
	if err := s.db.NewSelect().
		Model(&rows).
		OrderExpr("server ASC, id ASC").
		Scan(ctx); err != nil {
		return nil, fmt.Errorf("list registries: %w", err)
	}
	out := make([]RegistryView, 0, len(rows))
	for _, r := range rows {
		out = append(out, toView(r))
	}
	return out, nil
}

func (s *Service) Create(ctx context.Context, in CreateInput) (RegistryView, error) {
	server, err := provider.NormalizeRegistryServer(in.Server)
	if err != nil {
		return RegistryView{}, errs.BadRequest(err.Error())
	}
	username := strings.TrimSpace(in.Username)
	if username == "" {
		return RegistryView{}, errs.BadRequest("username is required")
	}
	if in.Password == "" {
		return RegistryView{}, errs.BadRequest("password or token is required")
	}

	enc, err := crypto.EncryptSecrets(s.secretKey, map[string]string{"password": in.Password})
	if err != nil {
		return RegistryView{}, fmt.Errorf("encrypt registry password: %w", err)
	}

	now := time.Now().UTC()
	row := &db.Registry{
		Server:            server,
		Username:          username,
		PasswordEncrypted: enc,
		IsInsecure:        in.IsInsecure,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if _, err := s.db.NewInsert().Model(row).Exec(ctx); err != nil {
		return RegistryView{}, db.WrapErr(err)
	}
	return toView(*row), nil
}

func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (RegistryView, error) {
	row := new(db.Registry)
	if err := s.db.NewSelect().Model(row).Where("id = ?", id).Scan(ctx); err != nil {
		return RegistryView{}, db.WrapErr(err)
	}

	serverChanged := false
	if in.Server != nil {
		server, err := provider.NormalizeRegistryServer(*in.Server)
		if err != nil {
			return RegistryView{}, errs.BadRequest(err.Error())
		}
		serverChanged = server != row.Server
		row.Server = server
	}
	insecureEscalated := in.IsInsecure != nil && *in.IsInsecure && !row.IsInsecure
	hasNewPassword := in.Password != nil && *in.Password != ""
	if (serverChanged || insecureEscalated) && !hasNewPassword {
		return RegistryView{}, errs.BadRequest("password must be re-entered when changing registry server or enabling insecure mode")
	}
	if in.Username != nil {
		username := strings.TrimSpace(*in.Username)
		if username == "" {
			return RegistryView{}, errs.BadRequest("username is required")
		}
		row.Username = username
	}
	if hasNewPassword {
		enc, err := crypto.EncryptSecrets(s.secretKey, map[string]string{"password": *in.Password})
		if err != nil {
			return RegistryView{}, fmt.Errorf("encrypt registry password: %w", err)
		}
		row.PasswordEncrypted = enc
	}
	if in.IsInsecure != nil {
		row.IsInsecure = *in.IsInsecure
	}
	row.UpdatedAt = time.Now().UTC()

	if _, err := s.db.NewUpdate().
		Model(row).
		Column("server", "username", "password_encrypted", "is_insecure", "updated_at").
		WherePK().
		Exec(ctx); err != nil {
		return RegistryView{}, db.WrapErr(err)
	}
	return toView(*row), nil
}

func (s *Service) Test(ctx context.Context, in TestInput) (TestResult, error) {
	server := in.Server
	username := strings.TrimSpace(in.Username)
	password := in.Password
	isInsecure := false
	if in.IsInsecure != nil {
		isInsecure = *in.IsInsecure
	}

	if in.ID != nil && *in.ID > 0 {
		row := new(db.Registry)
		if err := s.db.NewSelect().Model(row).Where("id = ?", *in.ID).Scan(ctx); err != nil {
			return TestResult{}, db.WrapErr(err)
		}
		serverChanged := false
		if strings.TrimSpace(server) == "" {
			server = row.Server
		} else {
			normIn, err := provider.NormalizeRegistryServer(server)
			if err != nil {
				return TestResult{}, errs.BadRequest(err.Error())
			}
			serverChanged = normIn != row.Server
		}
		if username == "" {
			username = row.Username
		}
		if in.IsInsecure == nil {
			isInsecure = row.IsInsecure
		}
		insecureEscalated := isInsecure && !row.IsInsecure
		if password == "" {
			if serverChanged || insecureEscalated {
				return TestResult{}, errs.BadRequest("password must be re-entered when changing registry server or enabling insecure mode")
			}
			dec, err := crypto.DecryptSecrets(s.secretKey, row.PasswordEncrypted)
			if err != nil {
				return TestResult{}, fmt.Errorf("decrypt registry password: %w", err)
			}
			password = dec["password"]
		}
	}

	normalized, err := provider.NormalizeRegistryServer(server)
	if err != nil {
		return TestResult{}, errs.BadRequest(err.Error())
	}
	if username == "" {
		return TestResult{}, errs.BadRequest("username is required")
	}
	if password == "" {
		return TestResult{}, errs.BadRequest("password or token is required")
	}

	if err := provider.TestRegistryAuth(ctx, provider.RegistryAuth{
		Server:     server,
		Username:   username,
		Password:   password,
		IsInsecure: isInsecure,
	}); err != nil {
		return TestResult{
			OK:     false,
			Server: normalized,
			Error:  err.Error(),
		}, nil
	}
	return TestResult{OK: true, Server: normalized}, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	res, err := s.db.NewDelete().Model((*db.Registry)(nil)).Where("id = ?", id).Exec(ctx)
	if err != nil {
		return db.WrapErr(err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errs.NotFound("registry not found")
	}
	return nil
}

func toView(r db.Registry) RegistryView {
	return RegistryView{
		ID:          r.ID,
		Server:      r.Server,
		Username:    r.Username,
		HasPassword: r.PasswordEncrypted != "",
		IsInsecure:  r.IsInsecure,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
}
