package crypto

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory         uint32 = 64 * 1024 // 64 MiB
	argonIterations     uint32 = 3
	argonParallelism    uint8  = 1
	argonSaltLen               = 16
	argonKeyLen         uint32 = 32
	argonMaxConcurrency        = 4 // caps peak Argon2id memory at 256 MiB
	argonWaitTimeout           = 10 * time.Second
)

var (
	ErrInvalidHash  = errors.New("invalid password hash format")
	ErrPasswordBusy = errors.New("password hashing concurrency limit reached")
	argonSem        = make(chan struct{}, argonMaxConcurrency)
)

func deriveArgonKey(ctx context.Context, password string, salt []byte, iterations, memory uint32, parallelism uint8, keyLen uint32) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	timer := time.NewTimer(argonWaitTimeout)
	defer timer.Stop()
	select {
	case argonSem <- struct{}{}:
		defer func() { <-argonSem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, ErrPasswordBusy
	}
	return argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, keyLen), nil
}

func HashPassword(ctx context.Context, password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key, err := deriveArgonKey(ctx, password, salt, argonIterations, argonMemory, argonParallelism, argonKeyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonIterations,
		argonParallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

func VerifyPassword(ctx context.Context, password, encodedHash string) (bool, error) {
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, ErrInvalidHash
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, ErrInvalidHash
	}

	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false, ErrInvalidHash
	}
	if memory == 0 || iterations == 0 || parallelism == 0 {
		return false, ErrInvalidHash
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, ErrInvalidHash
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) == 0 {
		return false, ErrInvalidHash
	}

	derived, err := deriveArgonKey(ctx, password, salt, iterations, memory, parallelism, uint32(len(expected)))
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(derived, expected) == 1, nil
}
