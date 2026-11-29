package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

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
	secret []byte
}

func NewAuthService(users *repository.UserRepository, secret string) *AuthService {
	return &AuthService{users: users, secret: []byte(secret)}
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
	return s.session(u)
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
	return s.session(u)
}

// Refresh issues a new token pair. shortcut: refresh tokens are stateless (no revocation list); store their jti if logout-everywhere is needed.
func (s *AuthService) Refresh(ctx context.Context, req dto.RefreshRequest) (dto.Session, error) {
	claims, err := jwtx.Verify(s.secret, jwtx.Refresh, req.RefreshToken)
	if err != nil {
		return dto.Session{}, ErrInvalidRefresh
	}
	u, err := s.users.FindByID(ctx, claims.Subject)
	if errors.Is(err, repository.ErrNotFound) {
		return dto.Session{}, ErrInvalidRefresh
	}
	if err != nil {
		return dto.Session{}, err
	}
	return s.session(u)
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

func (s *AuthService) session(u *model.User) (dto.Session, error) {
	access, err := jwtx.Sign(s.secret, jwtx.Access, u.ID, u.Email, u.Role)
	if err != nil {
		return dto.Session{}, err
	}
	refresh, err := jwtx.Sign(s.secret, jwtx.Refresh, u.ID, u.Email, u.Role)
	if err != nil {
		return dto.Session{}, err
	}
	return dto.Session{AccessToken: access, RefreshToken: refresh, User: toDTO(u)}, nil
}

func toDTO(u *model.User) dto.User { return dto.User{ID: u.ID, Email: u.Email, Role: u.Role} }
