package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrInvalidToken is returned when an access JWT is malformed, badly signed or expired.
var ErrInvalidToken = errors.New("invalid access token")

// Claims are the access JWT claims.
type Claims struct {
	Subject string `json:"sub"`
	Role    string `json:"role"`
	Issued  int64  `json:"iat"`
	Expires int64  `json:"exp"`
}

// jwtHeader is the fixed HS256 header, base64url encoded.
var jwtHeader = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

func signJWT(secret []byte, signingInput string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signingInput))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// IssueAccessJWT returns an HS256 JWT with sub=userID and role, valid for ttl from now.
func IssueAccessJWT(secret []byte, userID, role string, ttl time.Duration, now time.Time) (string, error) {
	payload, err := json.Marshal(Claims{
		Subject: userID, Role: role, Issued: now.Unix(), Expires: now.Add(ttl).Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("encode claims: %w", err)
	}
	input := jwtHeader + "." + base64.RawURLEncoding.EncodeToString(payload)
	return input + "." + signJWT(secret, input), nil
}

// ParseAccessJWT verifies the signature and expiry of token and returns its claims.
func ParseAccessJWT(secret []byte, token string, now time.Time) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != jwtHeader {
		return nil, ErrInvalidToken
	}
	want := signJWT(secret, parts[0]+"."+parts[1])
	if !hmac.Equal([]byte(want), []byte(parts[2])) {
		return nil, ErrInvalidToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil || c.Subject == "" {
		return nil, ErrInvalidToken
	}
	if now.Unix() >= c.Expires {
		return nil, ErrInvalidToken
	}
	return &c, nil
}

// NewRefreshToken returns a random opaque token (sent to the client) and its
// SHA-256 hash (the only form that is stored).
func NewRefreshToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("generate refresh token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashRefreshToken(token), nil
}

// HashRefreshToken returns the hex SHA-256 of an opaque refresh token.
func HashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
