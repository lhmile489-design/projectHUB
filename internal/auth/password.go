package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/crypto/scrypt"
)

// scrypt parameters are fixed at compile time so hashes remain verifiable.
// 32 MiB, 8 blocks, 1 parallelisation: tuned on the target machine to stay
// within the 50-150 ms budget recorded in PLAN-M1 5.1.
const (
	scryptN     = 32768
	scryptR     = 8
	scryptP     = 1
	scryptKey   = 32
	scryptSalt  = 16
	hashVersion = "scrypt"
)

var scryptKeyFunc = scrypt.Key

// hashSlots bounds concurrent scrypt runs. Each one holds about 32 MiB, and
// login is reachable without a session, so an unbounded number of them would
// let anonymous requests exhaust the memory of a small server.
var hashSlots = make(chan struct{}, hashConcurrency())

func hashConcurrency() int {
	return min(max(runtime.NumCPU(), 2), 4)
}

// deriveKey runs scrypt once a slot is free, giving up when ctx ends first.
func deriveKey(ctx context.Context, password, salt []byte, n, r, p, keyLen int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case hashSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-hashSlots }()
	return scryptKeyFunc(password, salt, n, r, p, keyLen)
}

// HashPassword returns a self-describing scrypt hash.
func HashPassword(password string) (string, error) {
	return hashPassword(context.Background(), password)
}

func hashPassword(ctx context.Context, password string) (string, error) {
	salt := make([]byte, scryptSalt)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key, err := deriveKey(ctx, []byte(password), salt, scryptN, scryptR, scryptP, scryptKey)
	if err != nil {
		return "", fmt.Errorf("derive password key: %w", err)
	}
	return fmt.Sprintf("%s$%d$%d$%d$%s$%s",
		hashVersion, scryptN, scryptR, scryptP,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// VerifyPassword reports whether password matches encoded. It returns an
// error only when the stored hash is malformed or uses unsupported parameters.
func VerifyPassword(encoded, password string) (bool, error) {
	return verifyPassword(context.Background(), encoded, password)
}

func verifyPassword(ctx context.Context, encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != hashVersion {
		return false, fmt.Errorf("unsupported password hash format")
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil {
		return false, fmt.Errorf("invalid scrypt N")
	}
	r, err := strconv.Atoi(parts[2])
	if err != nil {
		return false, fmt.Errorf("invalid scrypt r")
	}
	p, err := strconv.Atoi(parts[3])
	if err != nil {
		return false, fmt.Errorf("invalid scrypt p")
	}
	if n != scryptN || r != scryptR || p != scryptP {
		return false, fmt.Errorf("unsupported scrypt parameters")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("invalid scrypt salt")
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("invalid scrypt key")
	}
	got, err := deriveKey(ctx, []byte(password), salt, n, r, p, len(want))
	if err != nil {
		return false, fmt.Errorf("derive password key: %w", err)
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
