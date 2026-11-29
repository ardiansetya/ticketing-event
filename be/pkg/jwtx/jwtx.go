// Package jwtx signs and verifies the HS256 tokens shared by auth (issuer) and gateway (verifier).
package jwtx

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	AccessTTL  = 15 * time.Minute
	RefreshTTL = 7 * 24 * time.Hour
)

type Kind string

const (
	Access  Kind = "access"
	Refresh Kind = "refresh"
)

type Claims struct {
	Email string `json:"email"`
	Role  string `json:"role"`
	Kind  Kind   `json:"typ"`
	jwt.RegisteredClaims
}

// Sign issues a token. id becomes the jti; refresh tokens need it so they can be revoked.
func Sign(secret []byte, kind Kind, id, userID, email, role string) (string, error) {
	ttl := AccessTTL
	if kind == Refresh {
		ttl = RefreshTTL
	}
	now := time.Now()
	claims := Claims{Email: email, Role: role, Kind: kind, RegisteredClaims: jwt.RegisteredClaims{
		ID:        id,
		Subject:   userID,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
	}}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	if err != nil {
		return "", fmt.Errorf("sign %s token: %w", kind, err)
	}
	return s, nil
}

// MinSecretLen guards against weak HS256 keys; services refuse to start with a shorter JWT_SECRET.
const MinSecretLen = 32

// Verify checks signature, expiry, and that the token is of the expected kind.
func Verify(secret []byte, kind Kind, token string) (*Claims, error) {
	var c Claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return nil, fmt.Errorf("verify token: %w", err)
	}
	if c.Kind != kind || c.Subject == "" {
		return nil, errors.New("verify token: wrong token kind")
	}
	return &c, nil
}
