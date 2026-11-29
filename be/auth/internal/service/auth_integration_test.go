package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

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
	gdb := testkit.Postgres(t, auth.Migrations)
	// No grace here, so every replay counts as theft; the grace window is tested below.
	svc := service.NewAuthService(repository.NewUserRepository(gdb), repository.NewRefreshTokenRepository(gdb), secret, 0)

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

	// Rotation: each refresh token works once and yields a new one.
	refreshed, err := svc.Refresh(ctx, s.RefreshToken)
	if err != nil || refreshed.User.ID != s.User.ID || refreshed.RefreshToken == s.RefreshToken {
		t.Fatalf("refresh: %v", err)
	}
	if _, err := svc.Refresh(ctx, s.AccessToken); !errors.Is(err, service.ErrInvalidRefresh) {
		t.Fatal("an access token must not work as a refresh token")
	}
	// Replaying the old token is treated as theft: it fails and kills the session it was rotated into.
	if _, err := svc.Refresh(ctx, s.RefreshToken); !errors.Is(err, service.ErrInvalidRefresh) {
		t.Fatal("a rotated refresh token must not work twice")
	}
	if _, err := svc.Refresh(ctx, refreshed.RefreshToken); !errors.Is(err, service.ErrInvalidRefresh) {
		t.Fatal("reuse detection must revoke every session of the user")
	}

	// Logout revokes only the presented session.
	a, _ := svc.Login(ctx, dto.LoginRequest{Email: "budi@contoh.test", Password: "rahasia123"})
	b, _ := svc.Login(ctx, dto.LoginRequest{Email: "budi@contoh.test", Password: "rahasia123"})
	if err := svc.Logout(ctx, a.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if err := svc.Logout(ctx, "garbage"); err != nil {
		t.Fatal("logout with a bad token is a no-op")
	}
	b2, err := svc.Refresh(ctx, b.RefreshToken)
	if err != nil {
		t.Fatalf("other session stays valid after a normal logout: %v", err)
	}
	// Presenting the logged-out token again is also reuse, so it revokes the remaining session too.
	if _, err := svc.Refresh(ctx, a.RefreshToken); !errors.Is(err, service.ErrInvalidRefresh) {
		t.Fatal("logged-out token must not refresh")
	}
	if _, err := svc.Refresh(ctx, b2.RefreshToken); !errors.Is(err, service.ErrInvalidRefresh) {
		t.Fatal("replaying a revoked token must revoke the user's other sessions")
	}

	// Grace window: two tabs refreshing with the same cookie both get a session, but a logged-out
	// token still cannot be replayed.
	tabs := service.NewAuthService(repository.NewUserRepository(gdb), repository.NewRefreshTokenRepository(gdb), secret, time.Minute)
	c, _ := tabs.Login(ctx, dto.LoginRequest{Email: "budi@contoh.test", Password: "rahasia123"})
	if _, err := tabs.Refresh(ctx, c.RefreshToken); err != nil {
		t.Fatal(err)
	}
	second, err := tabs.Refresh(ctx, c.RefreshToken)
	if err != nil {
		t.Fatalf("concurrent refresh within the grace window must succeed: %v", err)
	}
	if _, err := tabs.Refresh(ctx, second.RefreshToken); err != nil {
		t.Fatalf("the session from the second tab stays valid: %v", err)
	}
	d, _ := tabs.Login(ctx, dto.LoginRequest{Email: "budi@contoh.test", Password: "rahasia123"})
	if err := tabs.Logout(ctx, d.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := tabs.Refresh(ctx, d.RefreshToken); !errors.Is(err, service.ErrInvalidRefresh) {
		t.Fatal("grace applies to rotation only, never to a logged-out token")
	}

	u, err := svc.User(ctx, s.User.ID)
	if err != nil || u.Email != "budi@contoh.test" {
		t.Fatalf("user lookup: %+v %v", u, err)
	}
	if _, err := svc.User(ctx, "0193f1c2-0000-7000-8000-0000000000ff"); !errors.Is(err, service.ErrUserNotFound) {
		t.Fatal("unknown user")
	}
}
