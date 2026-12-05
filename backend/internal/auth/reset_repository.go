package auth

import (
	"context"
	"errors"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/audit"
	"gorm.io/gorm"
)

// ResetRequest is one row of password_reset_requests (migration 1813, 1818):
// an issued link, or an attempt for an identifier with no account, which is
// kept only so the rate limit counts it.
type ResetRequest struct {
	ID string `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	// IdentifierSHA256 is the digest of what was typed into "forgot
	// password", kind and all: an address, a phone number or a Student ID.
	IdentifierSHA256 []byte `gorm:"type:bytea;not null;column:identifier_sha256"`
	// RequestGroup ties together the links one request issued, so that one
	// request for a phone number three siblings share counts once against
	// the per-identifier limit instead of three times.
	RequestGroup string     `gorm:"type:uuid;column:request_group"`
	RequesterIP  string     `gorm:"not null;column:requester_ip"`
	UserID       *string    `gorm:"type:uuid;column:user_id"`
	TokenSHA256  []byte     `gorm:"type:bytea;column:token_sha256"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	ExpiresAt    *time.Time `gorm:"column:expires_at"`
	UsedAt       *time.Time `gorm:"column:used_at"`
}

func (ResetRequest) TableName() string { return "password_reset_requests" }

// resetIPColumn keeps the stored client address short and printable; an
// unknown or malformed address is stored as the empty string, which the
// per-client limit then skips.
func resetIPColumn(ip string) string {
	if len(ip) > 64 {
		return ""
	}
	for _, r := range ip {
		if r < 0x20 || r > 0x7e {
			return ""
		}
	}
	return ip
}

// FindRecoveryCandidates returns the active accounts "forgot password" may
// recover with this identifier. A suspended account is not recovered by
// email and is left out, and so answers the same as an identifier nobody
// has. Whether each account has anywhere to send to is the service's
// decision, not this query's.
//
// An email address matches two things: the address an account signs in with,
// as it always has, and any verified recovery address. A phone number
// matches the number an account signs in with, which several siblings may
// share. A Student ID matches one student login.
func (r *GormRepository) FindRecoveryCandidates(ctx context.Context, identifier ResetIdentifier) ([]User, error) {
	query := r.db.WithContext(ctx).Where("is_active")
	switch identifier.Kind {
	case ResetByEmail:
		if IsPlaceholderEmail(identifier.Value) {
			// The address a student login gets instead of a mailbox. Nobody
			// reads it, so it recovers nothing.
			return nil, ErrNotFound
		}
		query = query.Where("email = ? OR (recovery_email = ? AND recovery_email_verified_at IS NOT NULL)", identifier.Value, identifier.Value)
	case ResetByPhone:
		query = query.Where("login_phone = ?", identifier.Value)
	case ResetByLoginID:
		query = query.Where("login_id = ?", identifier.Value)
	default:
		return nil, ErrNotFound
	}
	var users []User
	// The cap is a guard, not a rule: a family of more than eight sharing one
	// number is a data-entry mistake, not a household.
	if err := query.Order("created_at").Limit(8).Find(&users).Error; err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, ErrNotFound
	}
	return users, nil
}

// RecentResetAttempts counts the requests logged for this identifier and from
// this client since the given time. Issued links and logged misses both
// count, so an identifier with no account cannot be used to probe the limit.
// Requests are counted, not rows: one request for a shared phone number
// issues a link per sibling and still counts once.
func (r *GormRepository) RecentResetAttempts(ctx context.Context, identifierDigest []byte, ip string, since time.Time) (ResetAttempts, error) {
	var counts ResetAttempts
	db := r.db.WithContext(ctx).Model(&ResetRequest{}).
		Distinct("request_group").Where("created_at >= ?", since)
	if err := db.Session(&gorm.Session{}).Where("identifier_sha256 = ?", identifierDigest).Count(&counts.ByIdentifier).Error; err != nil {
		return ResetAttempts{}, err
	}
	if column := resetIPColumn(ip); column != "" {
		if err := db.Session(&gorm.Session{}).Where("requester_ip = ?", column).Count(&counts.ByIP).Error; err != nil {
			return ResetAttempts{}, err
		}
	}
	return counts, nil
}

// ResetRequestRetention is how long a row is kept. The rate limit only looks
// an hour back, and the lasting record of a reset is the audit event, so a
// week is generous; pruning on each write keeps a table that is otherwise
// written on every attempt, including refused ones, from growing for years.
// It needs no index of its own: the limits above cap the table at a size a
// scan of a few hundred rows covers.
const ResetRequestRetention = 7 * 24 * time.Hour

// pruneResetRequests drops rows past the retention period.
func pruneResetRequests(tx *gorm.DB, now time.Time) error {
	return tx.Where("created_at < ?", now.Add(-ResetRequestRetention)).Delete(&ResetRequest{}).Error
}

// LogResetAttempt records a request that issued no link.
func (r *GormRepository) LogResetAttempt(ctx context.Context, identifierDigest []byte, ip string, now time.Time) error {
	group, err := randomUUID()
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&ResetRequest{
			IdentifierSHA256: identifierDigest, RequestGroup: group,
			RequesterIP: resetIPColumn(ip), CreatedAt: now,
		}).Error; err != nil {
			return err
		}
		return pruneResetRequests(tx, now)
	})
}

// CreateResetTokens records the links one request issued and audits each in
// the same transaction. Only the SHA-256 of a token is stored, so the table
// cannot be read back into a working link, and an audit record names the
// account without the address: audit records never carry credentials.
//
// The rows share one request group, so the per-identifier limit counts this
// as a single request however many siblings answered to the number.
func (r *GormRepository) CreateResetTokens(ctx context.Context, identifierDigest []byte, ip string, issued []IssuedReset, now time.Time) error {
	if len(issued) == 0 {
		return nil
	}
	group, err := randomUUID()
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, link := range issued {
			expires := link.ExpiresAt
			userID := link.UserID
			if err := tx.Create(&ResetRequest{
				IdentifierSHA256: identifierDigest, RequestGroup: group,
				RequesterIP: resetIPColumn(ip), UserID: &userID,
				TokenSHA256: link.TokenDigest, CreatedAt: now, ExpiresAt: &expires,
			}).Error; err != nil {
				return err
			}
			if err := audit.Record(tx, nil, "user.password_reset_requested", "user", userID,
				map[string]any{
					"source":     "email_link",
					"expires_at": expires.UTC().Format(time.RFC3339),
					"of_group":   len(issued),
				}); err != nil {
				return err
			}
		}
		return pruneResetRequests(tx, now)
	})
}

// liveToken matches an unused link that has not expired and whose account is
// still active.
func liveToken(db *gorm.DB, tokenDigest []byte, now time.Time) *gorm.DB {
	return db.Where("token_sha256 = ? AND used_at IS NULL AND expires_at > ?", tokenDigest, now)
}

// ResetTokenUser returns the account a live link belongs to, leaving the link
// usable.
func (r *GormRepository) ResetTokenUser(ctx context.Context, tokenDigest []byte, now time.Time) (User, error) {
	var request ResetRequest
	err := liveToken(r.db.WithContext(ctx), tokenDigest, now).First(&request).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && request.UserID == nil) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	var user User
	err = r.db.WithContext(ctx).Where("id = ? AND is_active", *request.UserID).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return User{}, ErrNotFound
	}
	return user, err
}

// ConsumeResetToken sets the password through a live link. Everything happens
// in one transaction: the link is marked used, so a second attempt with the
// same link finds nothing; the account's other outstanding links are marked
// used too, so an older email in the same inbox stops working; the lockout
// and the forced password change are cleared, because the account has now
// chosen its own password; and every session is revoked, so a signed-in
// thief is signed out. It returns the account and the number of sessions
// revoked.
func (r *GormRepository) ConsumeResetToken(ctx context.Context, tokenDigest []byte, newHash string, now time.Time) (User, int64, error) {
	var user User
	var revoked int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Claiming the link first makes a second, concurrent use find no row.
		claim := liveToken(tx.Model(&ResetRequest{}), tokenDigest, now).Update("used_at", now)
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected == 0 {
			return ErrNotFound
		}
		var request ResetRequest
		if err := tx.Where("token_sha256 = ?", tokenDigest).First(&request).Error; err != nil {
			return err
		}
		if request.UserID == nil {
			return ErrNotFound
		}
		if err := tx.Where("id = ? AND is_active", *request.UserID).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if err := tx.Model(&User{}).Where("id = ?", user.ID).Updates(map[string]any{
			"password_hash": newHash, "failed_login_attempts": 0, "locked_until": nil,
			"must_change_password": false, "temporary_password_expires_at": nil, "updated_at": now,
		}).Error; err != nil {
			return err
		}
		// Any other link the account has outstanding dies with this one.
		if err := tx.Model(&ResetRequest{}).
			Where("user_id = ? AND used_at IS NULL AND token_sha256 IS NOT NULL", user.ID).
			Update("used_at", now).Error; err != nil {
			return err
		}
		sessions := tx.Model(&Session{}).Where("user_id = ? AND revoked_at IS NULL", user.ID).
			Updates(map[string]any{"revoked_at": now, "updated_at": now})
		if sessions.Error != nil {
			return sessions.Error
		}
		revoked = sessions.RowsAffected
		actor := user.ID
		return audit.Record(tx, &actor, "user.password_reset", "user", user.ID, map[string]any{
			"source": "email_link", "sessions_revoked": revoked,
		})
	})
	if err != nil {
		return User{}, 0, err
	}
	user.PasswordHash = newHash
	user.MustChangePassword = false
	return user, revoked, nil
}
