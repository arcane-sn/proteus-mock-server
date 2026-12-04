package auth

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrInvalidRefreshToken is returned when a refresh token is missing, unknown, expired,
// revoked or already used.
var ErrInvalidRefreshToken = errors.New("invalid refresh token")

// RefreshService rotates refresh tokens and issues access JWTs.
type RefreshService struct {
	users           *UserRepository
	tokens          *RefreshTokenRepository
	jwtSecret       []byte
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
}

// NewRefreshService returns a RefreshService.
func NewRefreshService(users *UserRepository, tokens *RefreshTokenRepository, jwtSecret string,
	accessTokenTTL, refreshTokenTTL time.Duration) *RefreshService {
	return &RefreshService{
		users: users, tokens: tokens, jwtSecret: []byte(jwtSecret),
		accessTokenTTL: accessTokenTTL, refreshTokenTTL: refreshTokenTTL,
	}
}

// Refresh validates rawToken, marks it used and returns a new access JWT and a new
// refresh token of the same family. Presenting an already used token revokes the whole
// family. Any rejected token yields ErrInvalidRefreshToken.
func (s *RefreshService) Refresh(ctx context.Context, rawToken string) (access, newRefresh string, err error) {
	if rawToken == "" {
		return "", "", ErrInvalidRefreshToken
	}
	old, err := s.tokens.LookupByTokenHash(ctx, HashRefreshToken(rawToken))
	if errors.Is(err, ErrNotFound) {
		return "", "", ErrInvalidRefreshToken
	}
	if err != nil {
		return "", "", err
	}
	if old.RevokedAt != nil {
		return "", "", ErrInvalidRefreshToken
	}
	if old.UsedAt != nil {
		return "", "", s.reuse(ctx, old)
	}
	now := time.Now().UTC()
	if !now.Before(old.ExpiresAt) {
		return "", "", ErrInvalidRefreshToken
	}
	user, err := s.users.GetByID(ctx, old.UserID)
	if errors.Is(err, ErrNotFound) {
		return "", "", ErrInvalidRefreshToken
	}
	if err != nil {
		return "", "", err
	}

	raw, hash, err := NewRefreshToken()
	if err != nil {
		return "", "", err
	}
	next := &RefreshToken{TokenHash: hash, ExpiresAt: now.Add(s.refreshTokenTTL)}
	if err := s.tokens.Rotate(ctx, user.ID, old, next); err != nil {
		if errors.Is(err, ErrNotFound) {
			// Lost a race with another use of the same token: treat it as reuse.
			return "", "", s.reuse(ctx, old)
		}
		return "", "", err
	}
	access, err = IssueAccessJWT(s.jwtSecret, user.ID, user.Role, s.accessTokenTTL, now)
	if err != nil {
		return "", "", err
	}
	return access, raw, nil
}

func (s *RefreshService) reuse(ctx context.Context, t *RefreshToken) error {
	if err := s.tokens.RevokeFamily(ctx, t.UserID, t.FamilyID); err != nil {
		return fmt.Errorf("revoke family on reuse: %w", err)
	}
	return ErrInvalidRefreshToken
}

// Logout revokes the presented refresh token when it is valid. An empty, unknown or
// already revoked token is not an error.
func (s *RefreshService) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	t, err := s.tokens.FindByTokenHash(ctx, HashRefreshToken(rawToken))
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.tokens.Revoke(ctx, t.UserID, t.ID); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}
