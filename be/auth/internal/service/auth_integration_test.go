package service_test

import (
	"context"
	"errors"
	"testing"

	"tiketku/auth"
	"tiketku/auth/internal/dto"
	"tiketku/auth/internal/repository"
	"tiketku/auth/internal/service"
	"tiketku/pkg/jwtx"
	"tiketku/pkg/testkit"
)

func TestAuthService(t *testing.T) {
	ctx := context.Background()
	const secret = "test-secret"
	svc := service.NewAuthService(repository.NewUserRepository(testkit.Postgres(t, auth.Migrations)), secret)

	s, err := svc.Register(ctx, dto.RegisterRequest{Email: "Budi@Contoh.test", Password: "rahasia123", Role: "buyer"})
	if err != nil || s.User.Email != "budi@contoh.test" || s.User.Role != "buyer" {
		t.Fatalf("register: %+v %v", s, err)
	}
	claims, err := jwtx.Verify([]byte(secret), jwtx.Access, s.AccessToken)
	if err != nil || claims.Subject != s.User.ID || claims.Role != "buyer" {
		t.Fatalf("access token: %+v %v", claims, err)
	}
	if _, err := svc.Register(ctx, dto.RegisterRequest{Email: "budi@contoh.test", Password: "lainlain1", Role: "organizer"}); !errors.Is(err, service.ErrEmailTaken) {
		t.Fatalf("duplicate email: %v", err)
	}

	if _, err := svc.Login(ctx, dto.LoginRequest{Email: "budi@contoh.test", Password: "salah"}); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Fatal("wrong password must fail")
	}
	if _, err := svc.Login(ctx, dto.LoginRequest{Email: "nobody@contoh.test", Password: "rahasia123"}); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Fatal("unknown email must fail the same way")
	}
	seeded, err := svc.Login(ctx, dto.LoginRequest{Email: "organizer@tiketku.test", Password: "password123"})
	if err != nil || seeded.User.Role != "organizer" {
		t.Fatalf("seeded organizer login: %v", err)
	}

	refreshed, err := svc.Refresh(ctx, dto.RefreshRequest{RefreshToken: s.RefreshToken})
	if err != nil || refreshed.User.ID != s.User.ID {
		t.Fatalf("refresh: %v", err)
	}
	if _, err := svc.Refresh(ctx, dto.RefreshRequest{RefreshToken: s.AccessToken}); !errors.Is(err, service.ErrInvalidRefresh) {
		t.Fatal("an access token must not work as a refresh token")
	}

	u, err := svc.User(ctx, s.User.ID)
	if err != nil || u.Email != "budi@contoh.test" {
		t.Fatalf("user lookup: %+v %v", u, err)
	}
	if _, err := svc.User(ctx, "0193f1c2-0000-7000-8000-0000000000ff"); !errors.Is(err, service.ErrUserNotFound) {
		t.Fatal("unknown user")
	}
}
