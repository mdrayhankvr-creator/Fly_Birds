package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"
)

// A recovery email on the account (migration 1818).
//
// Most students sign in with a Student ID or a phone number and have the
// placeholder address a student login gets, so "forgot password" has nowhere
// to send a link. The school cannot give every child a mailbox, but most
// families have one Gmail address already. This lets the account carry that
// address itself — and makes it prove, once, that it can read it, because an
// address nobody checked is a way to lose an account rather than recover one.

var (
	// ErrRecoveryEmailInvalid: not an address the school can send to. The
	// placeholder domain a student login gets is included: it is reserved
	// and mail never reaches it.
	ErrRecoveryEmailInvalid = errors.New("that is not an email address we can send to")
	// ErrRecoveryEmailSame: the address given is already on the account and
	// already verified, so there is nothing to do.
	ErrRecoveryEmailSame = errors.New("that address is already verified on this account")
	// ErrRecoveryEmailUnavailable: no mail relay is configured, so a
	// verification message could not be sent and the address would be
	// useless. Adding one is refused rather than stored unverified forever.
	ErrRecoveryEmailUnavailable = errors.New("this school does not send email yet")
	// ErrRecoveryEmailRateLimited: too many verification messages were asked
	// for recently.
	ErrRecoveryEmailRateLimited = errors.New("too many verification emails")
	// ErrRecoveryVerificationInvalid covers a verification link or code that
	// is unknown, already used, expired, guessed at too often, or left over
	// from an address the account has since changed. They are one error for
	// the same reason the reset link has one: a more precise answer tells a
	// guesser how close they were.
	ErrRecoveryVerificationInvalid = errors.New("this verification link is no longer valid")
)

const (
	// RecoveryVerificationLifetime is how long the link and the code work.
	// Half an hour: long enough to find the message on a phone during a
	// lesson, short enough that a forwarded message is not a standing key.
	RecoveryVerificationLifetime = 30 * time.Minute
	// RecoveryVerificationWindow is the period the send limit is counted over.
	RecoveryVerificationWindow = time.Hour
	// RecoveryVerificationMaxPerHour bounds verification messages for one
	// account: enough for a typo, a resend and a second address, not enough
	// to use the school's relay to post at somebody.
	RecoveryVerificationMaxPerHour = 5
	// RecoveryCodeMaxAttempts bounds guesses at the 6-digit fallback. A
	// million codes is plenty against five tries and nothing against
	// unlimited ones, so the row dies on the sixth.
	RecoveryCodeMaxAttempts = 5
	// recoveryCodeDigits is the length of the fallback code.
	recoveryCodeDigits = 6
)

// RecoveryVerification is one pending proof that the account reads an
// address: a row of recovery_email_verifications.
type RecoveryVerification struct {
	ID           string     `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID       string     `gorm:"type:uuid;not null;column:user_id"`
	Email        string     `gorm:"not null;column:email"`
	TokenSHA256  []byte     `gorm:"type:bytea;not null;column:token_sha256"`
	CodeSHA256   []byte     `gorm:"type:bytea;not null;column:code_sha256"`
	CodeAttempts int        `gorm:"not null;column:code_attempts"`
	RequesterIP  string     `gorm:"not null;column:requester_ip"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	ExpiresAt    time.Time  `gorm:"column:expires_at"`
	UsedAt       *time.Time `gorm:"column:used_at"`
}

func (RecoveryVerification) TableName() string { return "recovery_email_verifications" }

// RecoveryState is what the account's own settings page shows.
type RecoveryState struct {
	// Email is the address on the account, verified or not; empty when there
	// is none.
	Email string `json:"email,omitempty"`
	// Verified is true once a link or code from that address came back.
	Verified bool `json:"verified"`
	// PendingExpiresAt is when the outstanding verification stops working.
	// Nil when nothing is outstanding.
	PendingExpiresAt *time.Time `json:"pending_expires_at,omitempty"`
	// Available is false when the school has no mail relay, which is why the
	// box explains that email is not set up rather than offering a field.
	Available bool `json:"available"`
}

// RecoveryRepository stores recovery addresses and their verifications. It is
// part of ResetRepository because both are switched on by the same thing: a
// configured mail relay.
type RecoveryRepository interface {
	// RecoveryState returns the account's address, whether it is verified,
	// and when an outstanding verification expires.
	RecoveryState(ctx context.Context, userID string, now time.Time) (string, *time.Time, *time.Time, error)
	// RecentRecoveryVerifications counts the verification messages this
	// account has asked for since the given time.
	RecentRecoveryVerifications(ctx context.Context, userID string, since time.Time) (int64, error)
	// StartRecoveryVerification puts the address on the account as
	// unverified, kills any verification still outstanding, records the new
	// one and audits the change, all in one transaction. It returns the
	// address that was on the account before, so the old mailbox can be told.
	StartRecoveryVerification(ctx context.Context, userID, email string, tokenDigest, codeDigest []byte, ip string, now, expiresAt time.Time) (previous string, previousVerified bool, err error)
	// RecoveryVerificationTarget returns the account a live verification link
	// belongs to, and the address being verified, without using it up.
	RecoveryVerificationTarget(ctx context.Context, tokenDigest []byte, now time.Time) (User, string, error)
	// ConsumeRecoveryVerification marks a live verification used and the
	// address verified, in one audited transaction. The row is only honoured
	// while its address is still the one on the account.
	ConsumeRecoveryVerification(ctx context.Context, tokenDigest []byte, now time.Time) (User, string, error)
	// RecoveryCodeDigest returns the account's live verification: its token
	// digest, the code digest to compare against and how many guesses have
	// been spent. It counts this call as a guess, so a wrong code cannot be
	// retried forever, and refuses once the attempts are used up.
	RecoveryCodeDigest(ctx context.Context, userID string, now time.Time) (tokenDigest, codeDigest []byte, err error)
	// ClearRecoveryEmail removes the address and its flag, kills any pending
	// verification and audits it against the actor who asked. actor is nil
	// for the account acting on itself.
	ClearRecoveryEmail(ctx context.Context, actor *string, userID string, now time.Time) (User, string, error)
}

// NormalizeRecoveryEmail checks an address the account typed and returns the
// stored form: trimmed and lowercased, so the "forgot password" lookup is a
// plain equality match.
func NormalizeRecoveryEmail(raw string) (string, error) {
	email, err := NormalizeEmail(raw)
	if err != nil {
		return "", ErrRecoveryEmailInvalid
	}
	// The placeholder domain is reserved (.invalid): mail never reaches it,
	// so an account that put it here could never be recovered.
	if IsPlaceholderEmail(email) {
		return "", ErrRecoveryEmailInvalid
	}
	return email, nil
}

// recoveryCode makes the 6-digit fallback for people whose mail client
// strips links or who read the message on another device.
func recoveryCode() (string, error) {
	var out strings.Builder
	for i := 0; i < recoveryCodeDigits; i++ {
		digit, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		out.WriteString(digit.String())
	}
	return out.String(), nil
}

// NormalizeRecoveryCode strips what people type around a code — spaces, a
// dash in the middle, Bangla digits — and returns the six ASCII digits.
func NormalizeRecoveryCode(raw string) (string, bool) {
	cleaned := phoneBanglaDigits.Replace(strings.TrimSpace(raw))
	var digits strings.Builder
	for _, r := range cleaned {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case r == ' ' || r == '-' || r == '\t':
		default:
			return "", false
		}
	}
	code := digits.String()
	if len(code) != recoveryCodeDigits {
		return "", false
	}
	return code, true
}

// codeDigest identifies a code without storing it.
func codeDigest(code string) []byte {
	sum := sha256.Sum256([]byte(code))
	return sum[:]
}

// RecoveryEmailState is what the account's settings page reads. It answers
// even with no relay configured, so the page can explain why the field is
// not offered instead of showing nothing.
func (s *Service) RecoveryEmailState(ctx context.Context, userID string) (RecoveryState, error) {
	if !s.PasswordResetEmailEnabled() {
		return RecoveryState{Available: false}, nil
	}
	now := s.now()
	email, verifiedAt, pendingExpiry, err := s.reset.repo.RecoveryState(ctx, userID, now)
	if err != nil {
		return RecoveryState{}, err
	}
	return RecoveryState{Email: email, Verified: verifiedAt != nil, PendingExpiresAt: pendingExpiry, Available: true}, nil
}

// SetRecoveryEmail puts an address on the account and emails it a single-use
// link and a 6-digit code. The address counts for nothing until one of them
// comes back: until then the account has no verified address and cannot
// receive a reset link.
//
// The account's current password is required. Adding an address is as
// valuable to a thief as changing one — an address they control, verified,
// is the account — so a borrowed, signed-in browser is not enough on either
// path. When an address is replaced, the old mailbox is told, so the real
// owner hears about a change they did not make.
func (s *Service) SetRecoveryEmail(ctx context.Context, userID, rawEmail, currentPassword, ip, language string) (RecoveryState, error) {
	if !s.PasswordResetEmailEnabled() {
		return RecoveryState{}, ErrRecoveryEmailUnavailable
	}
	email, err := NormalizeRecoveryEmail(rawEmail)
	if err != nil {
		return RecoveryState{}, err
	}
	if !utf8.ValidString(currentPassword) || currentPassword == "" || len(currentPassword) > 72 {
		return RecoveryState{}, ErrInvalidCredentials
	}
	user, err := s.repo.FindActiveUser(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return RecoveryState{}, ErrInvalidSession
		}
		return RecoveryState{}, err
	}
	// The same padded comparison the sign-in path uses, so a wrong password
	// costs what a right one costs.
	if !s.verifyPadded(user.PasswordHash, currentPassword) {
		return RecoveryState{}, ErrInvalidCredentials
	}
	if user.RecoveryEmailVerified() && *user.RecoveryEmail == email {
		return RecoveryState{}, ErrRecoveryEmailSame
	}
	now := s.now()
	attempts, err := s.reset.repo.RecentRecoveryVerifications(ctx, userID, now.Add(-RecoveryVerificationWindow))
	if err != nil {
		return RecoveryState{}, err
	}
	if attempts >= RecoveryVerificationMaxPerHour {
		return RecoveryState{}, ErrRecoveryEmailRateLimited
	}
	token, err := randomOpaque()
	if err != nil {
		return RecoveryState{}, err
	}
	tokenDigest, err := hashOpaque(token)
	if err != nil {
		return RecoveryState{}, err
	}
	code, err := recoveryCode()
	if err != nil {
		return RecoveryState{}, err
	}
	expires := now.Add(RecoveryVerificationLifetime)
	previous, previousVerified, err := s.reset.repo.StartRecoveryVerification(ctx, userID, email, tokenDigest, codeDigest(code), ip, now, expires)
	if err != nil {
		return RecoveryState{}, err
	}
	go s.reset.deliverVerification(user, email, token, code, language, expires)
	// Only a verified address is told: an unverified one was never shown to
	// belong to anybody, so mailing it a notice would be mailing a stranger.
	if previousVerified && previous != "" && previous != email {
		go s.reset.deliverRecoveryChanged(user, previous, email, language)
	}
	return RecoveryState{Email: email, Verified: false, PendingExpiresAt: &expires, Available: true}, nil
}

// RecoveryVerificationTarget reports whose account a verification link
// belongs to without using it up, so the page can greet the right person.
// It is reached without signing in: the link is opened in whatever browser
// the mailbox is read on, usually not the one the address was typed in.
func (s *Service) RecoveryVerificationTarget(ctx context.Context, token string) (User, string, error) {
	if !s.PasswordResetEmailEnabled() {
		return User{}, "", ErrRecoveryEmailUnavailable
	}
	digest, err := hashOpaque(token)
	if err != nil {
		return User{}, "", ErrRecoveryVerificationInvalid
	}
	user, email, err := s.reset.repo.RecoveryVerificationTarget(ctx, digest, s.now())
	if errors.Is(err, ErrNotFound) {
		return User{}, "", ErrRecoveryVerificationInvalid
	}
	return user, email, err
}

// VerifyRecoveryEmail marks the address verified through the emailed link.
// The link works once.
func (s *Service) VerifyRecoveryEmail(ctx context.Context, token string) (User, string, error) {
	if !s.PasswordResetEmailEnabled() {
		return User{}, "", ErrRecoveryEmailUnavailable
	}
	digest, err := hashOpaque(token)
	if err != nil {
		return User{}, "", ErrRecoveryVerificationInvalid
	}
	user, email, err := s.reset.repo.ConsumeRecoveryVerification(ctx, digest, s.now())
	if errors.Is(err, ErrNotFound) {
		return User{}, "", ErrRecoveryVerificationInvalid
	}
	return user, email, err
}

// VerifyRecoveryEmailByCode is the fallback for a reader whose mail client
// swallowed the link: the 6-digit code from the message, typed into the
// settings page by the signed-in account. Guesses are counted and the
// verification dies when they run out.
func (s *Service) VerifyRecoveryEmailByCode(ctx context.Context, userID, rawCode string) (User, string, error) {
	if !s.PasswordResetEmailEnabled() {
		return User{}, "", ErrRecoveryEmailUnavailable
	}
	code, ok := NormalizeRecoveryCode(rawCode)
	if !ok {
		return User{}, "", ErrRecoveryVerificationInvalid
	}
	now := s.now()
	tokenDigest, expected, err := s.reset.repo.RecoveryCodeDigest(ctx, userID, now)
	if errors.Is(err, ErrNotFound) {
		return User{}, "", ErrRecoveryVerificationInvalid
	}
	if err != nil {
		return User{}, "", err
	}
	if subtle.ConstantTimeCompare(expected, codeDigest(code)) != 1 {
		return User{}, "", ErrRecoveryVerificationInvalid
	}
	// The code proves the same thing the link does, so it goes through the
	// same single-use path: one verification, one use, whichever arrives.
	user, email, err := s.reset.repo.ConsumeRecoveryVerification(ctx, tokenDigest, now)
	if errors.Is(err, ErrNotFound) {
		return User{}, "", ErrRecoveryVerificationInvalid
	}
	return user, email, err
}

// ClearRecoveryEmail removes the address from an account. actor is the
// administrator who asked, or nil when the account clears its own; either
// way the removal is audited, because losing a recovery address is how an
// account stops being recoverable.
func (s *Service) ClearRecoveryEmail(ctx context.Context, actor *string, userID string) (User, string, error) {
	if !s.PasswordResetEmailEnabled() {
		return User{}, "", ErrRecoveryEmailUnavailable
	}
	user, cleared, err := s.reset.repo.ClearRecoveryEmail(ctx, actor, userID, s.now())
	if errors.Is(err, ErrNotFound) {
		return User{}, "", ErrNotFound
	}
	return user, cleared, err
}
