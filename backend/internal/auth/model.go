package auth

import (
	"errors"
	"time"
)

var (
	ErrNotFound           = errors.New("record not found")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidSession     = errors.New("invalid session")
	ErrInvalidToken       = errors.New("invalid access token")
	ErrWeakPassword       = errors.New("password must be 12 to 72 UTF-8 bytes")
	ErrSamePassword       = errors.New("new password must differ from the current one")
	ErrAccountLocked      = errors.New("account is temporarily locked")
	// ErrTemporaryPasswordExpired: the password someone else set for the
	// account was never replaced and is past its expiry date.
	ErrTemporaryPasswordExpired = errors.New("temporary password has expired")
)

const (
	AccessLifetime  = 15 * time.Minute
	RefreshLifetime = 7 * 24 * time.Hour
	LockoutDuration = 15 * time.Minute
	MaxLoginFailure = 5
	// RefreshReuseGrace tolerates the refresh token a session has just
	// rotated away from, so two tabs refreshing at once — or a person who
	// navigates while the app is refreshing, which cancels the answer that
	// carried the new pair — do not lose the session they are holding. The
	// superseded pair is honoured once inside this window and then is a
	// replay like any other.
	RefreshReuseGrace = 30 * time.Second
	// TemporaryPasswordLifetime: a temporary password (admission, reset,
	// one-click, section or bulk logins) stops working this long after it
	// was issued if the account never set its own.
	TemporaryPasswordLifetime = 14 * 24 * time.Hour
)

var roles = map[string]bool{
	"admin": true, "head_teacher": true, "teacher": true,
	"student": true, "guardian": true, "accountant": true,
}

func ValidRole(role string) bool { return roles[role] }

type User struct {
	ID                  string     `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Email               string     `gorm:"not null;uniqueIndex" json:"email"`
	DisplayName         string     `gorm:"not null" json:"display_name"`
	PasswordHash        string     `gorm:"not null" json:"-"`
	Role                string     `gorm:"not null" json:"role"`
	IsActive            bool       `gorm:"not null" json:"-"`
	FailedLoginAttempts int        `gorm:"not null" json:"-"`
	LockedUntil         *time.Time `json:"-"`
	// MustChangePassword: the password was set by someone else (admission or
	// an administrator's reset); the account may only change it until it does.
	MustChangePassword bool `gorm:"not null;default:false" json:"must_change_password"`
	// TemporaryPasswordExpiresAt is when a temporary password stops working;
	// it only counts while MustChangePassword is set.
	TemporaryPasswordExpiresAt *time.Time `gorm:"column:temporary_password_expires_at" json:"-"`
	// LoginID is a student login's sign-in ID (Student ID or admission
	// number); staff and guardians have none and sign in with their email.
	LoginID *string `gorm:"column:login_id" json:"login_id,omitempty"`
	// LoginPhone is the number this account signs in with, stored as
	// +8801XXXXXXXXX. Staff numbers are unique; student accounts of one
	// family may share a guardian's number (migration 1811).
	LoginPhone *string `gorm:"column:login_phone" json:"login_phone,omitempty"`
	// RecoveryEmail is the mailbox the account itself gave for recovering a
	// forgotten password — typically a family Gmail address, because most
	// students sign in with a Student ID and have no mailbox of their own
	// (migration 1818). It is lowercased, and it is worth nothing until
	// RecoveryEmailVerifiedAt is set: an unverified address never receives a
	// reset link. It is serialized only to the account itself (/auth/me) and
	// to an administrator; no public page carries it.
	RecoveryEmail *string `gorm:"column:recovery_email" json:"recovery_email,omitempty"`
	// RecoveryEmailVerifiedAt is when a link or code from that mailbox came
	// back. Nil means "typed in, not proved".
	RecoveryEmailVerifiedAt *time.Time `gorm:"column:recovery_email_verified_at" json:"-"`
	CreatedAt               time.Time  `json:"-"`
	UpdatedAt               time.Time  `json:"-"`
}

func (User) TableName() string { return "users" }

// RecoveryEmailVerified reports whether the account has a recovery address it
// has proved it reads. Only such an address may receive a reset link.
func (u User) RecoveryEmailVerified() bool {
	return u.RecoveryEmail != nil && *u.RecoveryEmail != "" && u.RecoveryEmailVerifiedAt != nil
}

// RecoveryAddress is where this account's password mail can be sent, and the
// empty string when there is nowhere to send it.
//
// A verified recovery address comes first, because the account chose it
// itself and proved it reads it. Failing that, the address the account signs
// in with is used, as it was before recovery addresses existed: an
// administrator entered it for a member of staff, so the school vouches for
// it. A student login's placeholder address is not a mailbox and is never
// used.
func (u User) RecoveryAddress() string {
	if u.RecoveryEmailVerified() {
		return *u.RecoveryEmail
	}
	if u.Email != "" && !IsPlaceholderEmail(u.Email) {
		return u.Email
	}
	return ""
}

// TemporaryPasswordExpired reports whether the account still has a temporary
// password and it is past its expiry date.
func (u User) TemporaryPasswordExpired(now time.Time) bool {
	return u.MustChangePassword && u.TemporaryPasswordExpiresAt != nil && !u.TemporaryPasswordExpiresAt.After(now)
}

type Session struct {
	ID          string    `gorm:"type:uuid;primaryKey"`
	UserID      string    `gorm:"type:uuid;not null"`
	RefreshHash []byte    `gorm:"type:bytea;not null"`
	CSRFHash    []byte    `gorm:"type:bytea;not null"`
	ExpiresAt   time.Time `gorm:"not null"`
	RevokedAt   *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (Session) TableName() string { return "auth_sessions" }

// RefreshHistory records a refresh token hash a session has rotated away from.
type RefreshHistory struct {
	RefreshHash []byte    `gorm:"type:bytea;primaryKey"`
	SessionID   string    `gorm:"type:uuid;not null"`
	RotatedAt   time.Time `gorm:"not null"`
	// CSRFHash is the CSRF token that was rotated away with it. The two
	// always travel together, so a superseded refresh token is honoured
	// inside the grace window only when its own CSRF token comes with it.
	CSRFHash []byte `gorm:"type:bytea"`
	// UsedAt is when the grace window was spent. Once set, presenting this
	// token again is a replay and revokes the session.
	UsedAt *time.Time
}

func (RefreshHistory) TableName() string { return "auth_refresh_history" }
