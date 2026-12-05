package auth

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/database"
	"gorm.io/gorm"
)

// The bug these tests describe: the server rotates the refresh cookie and the
// CSRF token before it answers, so when the browser cancels that answer — a
// person navigating while the app refreshes — the only pair they still hold is
// the one the server has just superseded. Treating that as a replay signed
// them out. It is now honoured once, inside RefreshReuseGrace, and the session
// moves to a pair the second answer can actually deliver.

type graceFixture struct {
	t       *testing.T
	ctx     context.Context
	db      *gorm.DB
	service *Service
	clock   time.Time
	userID  string
}

func newGraceFixture(t *testing.T) *graceFixture {
	t.Helper()
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AUTH_TEST_DATABASE_URL is unset; PostgreSQL integration test not run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(NewRepository(db), bytes.Repeat([]byte{0x71}, 32))
	if err != nil {
		t.Fatal(err)
	}
	// The clock starts a few minutes back, so that advancing it inside a
	// test still issues access tokens dated in the past: a token stamped in
	// the future is refused by the verifier, which would hide the behaviour
	// under test.
	f := &graceFixture{t: t, ctx: ctx, db: db, service: service, clock: time.Now().UTC().Add(-5 * time.Minute)}
	service.now = func() time.Time { return f.clock }
	return f
}

const gracePassword = "Refresh-grace-password-2026!"

// user creates one throwaway account and remembers it for cleanup.
func (f *graceFixture) user(prefix string) User {
	f.t.Helper()
	random, err := randomOpaque()
	if err != nil {
		f.t.Fatal(err)
	}
	user, err := f.service.BootstrapUser(f.ctx, prefix+"-"+strings.ToLower(random[:12])+"@example.test", gracePassword, "teacher")
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = f.db.Exec("DELETE FROM users WHERE id = ?", user.ID).Error })
	if f.userID == "" {
		f.userID = user.ID
	}
	return user
}

func (f *graceFixture) login(user User) Credentials {
	f.t.Helper()
	credentials, err := f.service.Login(f.ctx, user.Email, gracePassword)
	if err != nil {
		f.t.Fatal(err)
	}
	return credentials
}

func (f *graceFixture) refresh(credentials Credentials) (Credentials, error) {
	f.t.Helper()
	return f.service.Refresh(f.ctx, credentials.RefreshToken, credentials.CSRFToken)
}

// events counts audit events of one action against a user.
func (f *graceFixture) events(action, userID string) int64 {
	f.t.Helper()
	var count int64
	if err := f.db.Table("audit_events").Where("action = ? AND target_id = ?", action, userID).Count(&count).Error; err != nil {
		f.t.Fatal(err)
	}
	return count
}

// TestPostgresRefreshGraceKeepsTheSessionAlive is the navigation case itself:
// the answer carrying the new pair never arrived, so the browser retries with
// the pair it has. That retry must work, exactly once.
func TestPostgresRefreshGraceKeepsTheSessionAlive(t *testing.T) {
	f := newGraceFixture(t)
	user := f.user("grace")
	first := f.login(user)

	// The answer to this refresh is the one the browser cancels: the server
	// has rotated, but nobody holds `lost`.
	lost, err := f.refresh(first)
	if err != nil {
		t.Fatal(err)
	}

	// A second or two later the app tries again with the only pair it has.
	f.clock = f.clock.Add(2 * time.Second)
	recovered, err := f.refresh(first)
	if err != nil {
		t.Fatalf("the superseded pair was refused inside the grace window: %v", err)
	}
	if recovered.RefreshToken == first.RefreshToken || recovered.CSRFToken == first.CSRFToken {
		t.Fatal("the grace answer handed back the superseded pair instead of a current one")
	}
	if recovered.User.ID != user.ID {
		t.Fatalf("the grace answer named another account: %s", recovered.User.ID)
	}
	if _, err := f.service.Authenticate(f.ctx, recovered.AccessToken); err != nil {
		t.Fatalf("the access token from the grace answer does not work: %v", err)
	}
	if f.events("auth.refresh_grace_used", user.ID) != 1 {
		t.Fatal("the grace use was not audited exactly once")
	}

	// The pair it was given carries the session on as normal.
	f.clock = f.clock.Add(time.Minute)
	next, err := f.refresh(recovered)
	if err != nil {
		t.Fatalf("the recovered pair cannot refresh: %v", err)
	}

	// The pair the cancelled answer carried is superseded like any other, so
	// it is not a replay: it is simply no longer current.
	if _, err := f.refresh(lost); err != nil && !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("the lost pair: %v", err)
	}

	// Once spent, the grace is spent: presenting the same superseded pair
	// again is a replay, and the session goes.
	f.clock = f.clock.Add(time.Second)
	if _, err := f.refresh(first); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("the grace was honoured twice: %v", err)
	}
	if f.events("auth.refresh_reuse_detected", user.ID) != 1 {
		t.Fatal("the replay was not audited")
	}
	if _, err := f.service.Authenticate(f.ctx, next.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("the session survived the replay")
	}
	if _, err := f.service.Login(f.ctx, user.Email, gracePassword); err != nil {
		t.Fatalf("the person cannot sign in again: %v", err)
	}
}

// TestPostgresRefreshOutsideGraceRevokes: a token kept for longer than the
// window is a copied token, whatever cancelled what.
func TestPostgresRefreshOutsideGraceRevokes(t *testing.T) {
	f := newGraceFixture(t)
	user := f.user("stale")
	first := f.login(user)
	second, err := f.refresh(first)
	if err != nil {
		t.Fatal(err)
	}

	f.clock = f.clock.Add(RefreshReuseGrace + time.Second)
	if _, err := f.refresh(first); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("a token older than the window was accepted: %v", err)
	}
	if _, err := f.refresh(second); !errors.Is(err, ErrInvalidSession) {
		t.Fatal("the current pair survived a replay")
	}
	if _, err := f.service.Authenticate(f.ctx, second.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("the access token survived a replay")
	}
	if f.events("auth.refresh_reuse_detected", user.ID) != 1 {
		t.Fatal("the replay was not audited exactly once")
	}
	if f.events("auth.refresh_grace_used", user.ID) != 0 {
		t.Fatal("a stale token was recorded as a grace use")
	}
}

// TestPostgresRefreshGraceNeedsItsOwnCSRFToken: the pair travels together, so
// a superseded refresh cookie on its own — or with somebody else's CSRF
// token — is not the innocent case.
func TestPostgresRefreshGraceNeedsItsOwnCSRFToken(t *testing.T) {
	f := newGraceFixture(t)
	user := f.user("pair")
	first := f.login(user)
	second, err := f.refresh(first)
	if err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(time.Second)
	if _, err := f.service.Refresh(f.ctx, first.RefreshToken, second.CSRFToken); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("a superseded refresh token was accepted with another CSRF token: %v", err)
	}
	if f.events("auth.refresh_reuse_detected", user.ID) != 1 {
		t.Fatal("a mismatched pair was not treated as a replay")
	}
	if _, err := f.refresh(second); !errors.Is(err, ErrInvalidSession) {
		t.Fatal("the session survived a mismatched pair")
	}
}

// TestPostgresRefreshGraceStaysInItsOwnFamily: one device's replay must not
// disturb another device of the same person, and a token belonging to another
// session is never honoured by this one.
func TestPostgresRefreshGraceStaysInItsOwnFamily(t *testing.T) {
	f := newGraceFixture(t)
	user := f.user("family")
	other := f.user("other")

	phone := f.login(user)
	laptop := f.login(user)
	elsewhere := f.login(other)

	phoneSecond, err := f.refresh(phone)
	if err != nil {
		t.Fatal(err)
	}
	laptopSecond, err := f.refresh(laptop)
	if err != nil {
		t.Fatal(err)
	}

	// The phone's superseded pair, replayed late, ends the phone's session.
	f.clock = f.clock.Add(RefreshReuseGrace + time.Second)
	if _, err := f.refresh(phone); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("a stale token was accepted: %v", err)
	}
	if _, err := f.refresh(phoneSecond); !errors.Is(err, ErrInvalidSession) {
		t.Fatal("the phone's session survived its own replay")
	}

	// The laptop and the other account are untouched.
	if _, err := f.service.Authenticate(f.ctx, laptopSecond.AccessToken); err != nil {
		t.Fatalf("the laptop was signed out by the phone's replay: %v", err)
	}
	laptopThird, err := f.refresh(laptopSecond)
	if err != nil {
		t.Fatalf("the laptop cannot refresh: %v", err)
	}
	if _, err := f.refresh(elsewhere); err != nil {
		t.Fatalf("another account was affected: %v", err)
	}

	// The laptop's own cancelled answer is still recoverable afterwards.
	lost, err := f.refresh(laptopThird)
	if err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(time.Second)
	if _, err := f.refresh(laptopThird); err != nil {
		t.Fatalf("the laptop's grace window was closed by the phone's replay: %v", err)
	}
	if _, err := f.refresh(lost); err != nil && !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("the laptop's lost pair: %v", err)
	}
}
