package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Storage for recovery addresses and their verifications (migration 1818).
//
// Two rules run through all of it. An address is only honoured while it is
// still the address on the account, so a verification left over from an
// address the person has since changed cannot quietly verify the new one.
// And every change is audited, because a recovery address is a way into the
// account: adding, verifying and clearing one all belong in the log.

// RecoveryVerificationRetention is how long a spent or expired verification
// row is kept. The send limit only looks an hour back and the lasting record
// is the audit event, so a day is already generous; pruning on each write
// keeps a table written on every attempt from growing for years.
const RecoveryVerificationRetention = 24 * time.Hour

func pruneRecoveryVerifications(tx *gorm.DB, now time.Time) error {
	return tx.Where("created_at < ?", now.Add(-RecoveryVerificationRetention)).Delete(&RecoveryVerification{}).Error
}

// RecoveryState returns the address on the account, when it was verified and
// when an outstanding verification expires.
func (r *GormRepository) RecoveryState(ctx context.Context, userID string, now time.Time) (string, *time.Time, *time.Time, error) {
	var user User
	if err := r.db.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil, nil, ErrNotFound
		}
		return "", nil, nil, err
	}
	email := ""
	if user.RecoveryEmail != nil {
		email = *user.RecoveryEmail
	}
	var pending *time.Time
	if email != "" && user.RecoveryEmailVerifiedAt == nil {
		var row RecoveryVerification
		err := r.db.WithContext(ctx).
			Where("user_id = ? AND email = ? AND used_at IS NULL AND expires_at > ?", userID, email, now).
			Order("created_at DESC").First(&row).Error
		if err == nil {
			expires := row.ExpiresAt
			pending = &expires
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil, nil, err
		}
	}
	return email, user.RecoveryEmailVerifiedAt, pending, nil
}

// RecentRecoveryVerifications counts the verification messages this account
// has asked for since the given time.
func (r *GormRepository) RecentRecoveryVerifications(ctx context.Context, userID string, since time.Time) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&RecoveryVerification{}).
		Where("user_id = ? AND created_at >= ?", userID, since).Count(&count).Error
	return count, err
}

// StartRecoveryVerification stores the address as unverified and records the
// new verification. Everything is one transaction: the address replaces
// whatever was there and loses its verified flag, every verification still
// outstanding for the account is marked used so an older message in the same
// inbox stops working, and the change is audited. It returns the address
// that was there before and whether that one was verified, so the right
// mailbox can be told about the change.
func (r *GormRepository) StartRecoveryVerification(ctx context.Context, userID, email string, tokenDigest, codeDigest []byte, ip string, now, expiresAt time.Time) (string, bool, error) {
	var previous string
	var previousVerified bool
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user User
		if err := tx.Where("id = ? AND is_active", userID).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if user.RecoveryEmail != nil {
			previous = *user.RecoveryEmail
		}
		previousVerified = user.RecoveryEmailVerified()
		if err := tx.Model(&User{}).Where("id = ?", userID).Updates(map[string]any{
			"recovery_email": email, "recovery_email_verified_at": nil, "updated_at": now,
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&RecoveryVerification{}).
			Where("user_id = ? AND used_at IS NULL", userID).
			Update("used_at", now).Error; err != nil {
			return err
		}
		if err := tx.Create(&RecoveryVerification{
			UserID: userID, Email: email, TokenSHA256: tokenDigest, CodeSHA256: codeDigest,
			RequesterIP: resetIPColumn(ip), CreatedAt: now, ExpiresAt: expiresAt,
		}).Error; err != nil {
			return err
		}
		actor := userID
		// The audit record names the account and whether an address was
		// replaced, never the address itself: an audit log is read by more
		// people than the account's own settings page.
		if err := audit.Record(tx, &actor, "user.recovery_email_set", "user", userID, map[string]any{
			"replaced_verified_address": previousVerified,
			"expires_at":                expiresAt.UTC().Format(time.RFC3339),
		}); err != nil {
			return err
		}
		return pruneRecoveryVerifications(tx, now)
	})
	return previous, previousVerified, err
}

// liveVerification matches an unused verification that has not expired.
func liveVerification(db *gorm.DB, tokenDigest []byte, now time.Time) *gorm.DB {
	return db.Where("token_sha256 = ? AND used_at IS NULL AND expires_at > ?", tokenDigest, now)
}

// RecoveryVerificationTarget returns the account a live verification belongs
// to and the address being verified, leaving the verification usable.
func (r *GormRepository) RecoveryVerificationTarget(ctx context.Context, tokenDigest []byte, now time.Time) (User, string, error) {
	var row RecoveryVerification
	err := liveVerification(r.db.WithContext(ctx), tokenDigest, now).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return User{}, "", ErrNotFound
	}
	if err != nil {
		return User{}, "", err
	}
	var user User
	err = r.db.WithContext(ctx).Where("id = ? AND is_active", row.UserID).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return User{}, "", ErrNotFound
	}
	if err != nil {
		return User{}, "", err
	}
	// A verification for an address the account has since changed is stale:
	// honouring it would verify an address nobody asked about.
	if user.RecoveryEmail == nil || *user.RecoveryEmail != row.Email {
		return User{}, "", ErrNotFound
	}
	return user, row.Email, nil
}

// ConsumeRecoveryVerification marks the verification used and the address
// verified. Claiming the row first makes a second, concurrent use — the link
// clicked twice, or the link and the code together — find nothing.
func (r *GormRepository) ConsumeRecoveryVerification(ctx context.Context, tokenDigest []byte, now time.Time) (User, string, error) {
	var user User
	var email string
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		claim := liveVerification(tx.Model(&RecoveryVerification{}), tokenDigest, now).Update("used_at", now)
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected == 0 {
			return ErrNotFound
		}
		var row RecoveryVerification
		if err := tx.Where("token_sha256 = ?", tokenDigest).First(&row).Error; err != nil {
			return err
		}
		if err := tx.Where("id = ? AND is_active", row.UserID).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if user.RecoveryEmail == nil || *user.RecoveryEmail != row.Email {
			return ErrNotFound
		}
		if err := tx.Model(&User{}).Where("id = ? AND recovery_email = ?", row.UserID, row.Email).Updates(map[string]any{
			"recovery_email_verified_at": now, "updated_at": now,
		}).Error; err != nil {
			return err
		}
		email = row.Email
		verifiedAt := now
		user.RecoveryEmailVerifiedAt = &verifiedAt
		actor := row.UserID
		return audit.Record(tx, &actor, "user.recovery_email_verified", "user", row.UserID, map[string]any{
			"domain": emailDomain(row.Email),
		})
	})
	if err != nil {
		return User{}, "", err
	}
	return user, email, nil
}

// RecoveryCodeDigest returns the account's live verification for comparing a
// typed code against, and spends one of its guesses. When the guesses are
// gone the verification is marked used, so the code cannot be walked: the
// person asks for a new message instead.
func (r *GormRepository) RecoveryCodeDigest(ctx context.Context, userID string, now time.Time) ([]byte, []byte, error) {
	var token, code []byte
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row RecoveryVerification
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND used_at IS NULL AND expires_at > ?", userID, now).
			Order("created_at DESC").First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if row.CodeAttempts >= RecoveryCodeMaxAttempts {
			return tx.Model(&RecoveryVerification{}).Where("id = ?", row.ID).Update("used_at", now).Error
		}
		if err := tx.Model(&RecoveryVerification{}).Where("id = ?", row.ID).
			Update("code_attempts", gorm.Expr("code_attempts + 1")).Error; err != nil {
			return err
		}
		token, code = row.TokenSHA256, row.CodeSHA256
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if token == nil {
		// The guesses were used up and the verification has just been
		// retired; the caller must not be told which of the two it was.
		return nil, nil, ErrNotFound
	}
	return token, code, nil
}

// ClearRecoveryEmail removes the address and its flag and kills any pending
// verification. It returns the account and the address that was removed.
func (r *GormRepository) ClearRecoveryEmail(ctx context.Context, actor *string, userID string, now time.Time) (User, string, error) {
	var user User
	var cleared string
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", userID).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if user.RecoveryEmail != nil {
			cleared = *user.RecoveryEmail
		}
		verified := user.RecoveryEmailVerified()
		if err := tx.Model(&User{}).Where("id = ?", userID).Updates(map[string]any{
			"recovery_email": nil, "recovery_email_verified_at": nil, "updated_at": now,
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&RecoveryVerification{}).
			Where("user_id = ? AND used_at IS NULL", userID).
			Update("used_at", now).Error; err != nil {
			return err
		}
		user.RecoveryEmail = nil
		user.RecoveryEmailVerifiedAt = nil
		if cleared == "" {
			// Nothing was there; no change to record.
			return nil
		}
		return audit.Record(tx, actor, "user.recovery_email_cleared", "user", userID, map[string]any{
			"was_verified": verified, "domain": emailDomain(cleared),
		})
	})
	if err != nil {
		return User{}, "", err
	}
	return user, cleared, nil
}

// emailDomain is the part of an address that is safe to put in an audit
// record: it says "a Gmail address was added" without putting a family's
// address into a log that administrators export.
func emailDomain(email string) string {
	if at := strings.LastIndex(email, "@"); at >= 0 {
		return email[at+1:]
	}
	return ""
}
