package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"tiketku/auth/internal/dto"
	"tiketku/auth/internal/model"
	"tiketku/auth/internal/repository"
	"tiketku/pkg/jwtx"
)

var (
	ErrEmailTaken         = errors.New("email taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidRefresh     = errors.New("invalid refresh token")
	ErrUserNotFound       = errors.New("user not found")
)

type AuthService struct {
	users  *repository.UserRepository
	tokens *repository.RefreshTokenRepository
	secret []byte
	// reuseGrace lets a just-rotated token refresh again (two tabs refreshing at the same moment)
	// instead of being treated as stolen.
	reuseGrace time.Duration
}

func NewAuthService(users *repository.UserRepository, tokens *repository.RefreshTokenRepository, secret string, reuseGrace time.Duration) *AuthService {
	return &AuthService{users: users, tokens: tokens, secret: []byte(secret), reuseGrace: reuseGrace}
}

func (s *AuthService) Register(ctx context.Context, req dto.RegisterRequest) (dto.Session, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return dto.Session{}, fmt.Errorf("hash password: %w", err)
	}
	u := &model.User{ID: uuid.Must(uuid.NewV7()).String(), Email: strings.ToLower(req.Email), PasswordHash: string(hash), Role: req.Role}
	if err := s.users.Create(ctx, u); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return dto.Session{}, ErrEmailTaken
		}
		return dto.Session{}, err
	}
	return s.session(ctx, u)
}

func (s *AuthService) Login(ctx context.Context, req dto.LoginRequest) (dto.Session, error) {
	u, err := s.users.FindByEmail(ctx, strings.ToLower(req.Email))
	if errors.Is(err, repository.ErrNotFound) {
		return dto.Session{}, ErrInvalidCredentials
	}
	if err != nil {
		return dto.Session{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		return dto.Session{}, ErrInvalidCredentials
	}
	return s.session(ctx, u)
}

// Refresh rotates the refresh token: the presented one is revoked and a new pair is issued.
// Presenting an already-revoked token means it was copied, so every session of that user is revoked,
// unless it was rotated within reuseGrace (a concurrent refresh from another tab).
func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (dto.Session, error) {
	claims, err := jwtx.Verify(s.secret, jwtx.Refresh, refreshToken)
	if err != nil {
		return dto.Session{}, ErrInvalidRefresh
	}
	active, err := s.tokens.Rotate(ctx, claims.ID)
	if err != nil {
		return dto.Session{}, err
	}
	if !active && s.reuseGrace > 0 {
		if active, err = s.tokens.RotatedWithin(ctx, claims.ID, s.reuseGrace); err != nil {
			return dto.Session{}, err
		}
	}
	if !active {
		if err := s.tokens.RevokeAllForUser(ctx, claims.Subject); err != nil {
			return dto.Session{}, err
		}
		return dto.Session{}, ErrInvalidRefresh
	}
	u, err := s.users.FindByID(ctx, claims.Subject)
	if errors.Is(err, repository.ErrNotFound) {
		return dto.Session{}, ErrInvalidRefresh
	}
	if err != nil {
		return dto.Session{}, err
	}
	return s.session(ctx, u)
}

// Logout revokes the presented refresh token. Unknown or invalid tokens are a no-op.
func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	claims, err := jwtx.Verify(s.secret, jwtx.Refresh, refreshToken)
	if err != nil {
		return nil
	}
	_, err = s.tokens.Revoke(ctx, claims.ID)
	return err
}

func (s *AuthService) User(ctx context.Context, id string) (dto.User, error) {
	u, err := s.users.FindByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return dto.User{}, ErrUserNotFound
	}
	if err != nil {
		return dto.User{}, err
	}
	return toDTO(u), nil
}

func (s *AuthService) session(ctx context.Context, u *model.User) (dto.Session, error) {
	access, err := jwtx.Sign(s.secret, jwtx.Access, "", u.ID, u.Email, u.Role)
	if err != nil {
		return dto.Session{}, err
	}
	jti := uuid.Must(uuid.NewV7()).String()
	refresh, err := jwtx.Sign(s.secret, jwtx.Refresh, jti, u.ID, u.Email, u.Role)
	if err != nil {
		return dto.Session{}, err
	}
	now := time.Now().UTC()
	if err := s.tokens.Create(ctx, &model.RefreshToken{ID: jti, UserID: u.ID, ExpiresAt: now.Add(jwtx.RefreshTTL), CreatedAt: now}); err != nil {
		return dto.Session{}, err
	}
	return dto.Session{AccessToken: access, RefreshToken: refresh, User: toDTO(u)}, nil
}

func toDTO(u *model.User) dto.User { return dto.User{ID: u.ID, Email: u.Email, Role: u.Role} }
