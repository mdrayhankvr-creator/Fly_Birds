package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository interface {
	FindUserByEmail(context.Context, string) (User, error)
	FindUserByLoginID(context.Context, string) (User, error)
	FindUsersByLoginPhone(context.Context, string) ([]User, error)
	StudentAvatar(context.Context, string) (string, string, error)
	RecordLoginFailure(context.Context, string, time.Time) error
	ClearLoginFailures(context.Context, string, time.Time) error
	CreateSession(context.Context, *Session) error
	RotateSession(context.Context, []byte, []byte, []byte, []byte, time.Time, time.Time) (Session, User, error)
	FindActiveUser(context.Context, string) (User, error)
	ChangePassword(context.Context, string, string, string, string, time.Time) (int64, error)
	RevokeSession(context.Context, []byte, []byte, time.Time) error
	ActiveUserBySession(context.Context, string, time.Time) (User, error)
	CreateUser(context.Context, *User) error
	HasPermission(context.Context, string, string) (bool, error)
	PermissionsForUser(context.Context, string) ([]string, error)
}

type GormRepository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) *GormRepository { return &GormRepository{db: db} }

func (r *GormRepository) FindUserByEmail(ctx context.Context, email string) (User, error) {
	var user User
	err := r.db.WithContext(ctx).Where("email = ?", email).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return User{}, ErrNotFound
	}
	return user, err
}

// FindUsersByLoginPhone finds every account that signs in with a number,
// oldest first. A staff number matches one account; a guardian's number may
// match several children of one family.
func (r *GormRepository) FindUsersByLoginPhone(ctx context.Context, phone string) ([]User, error) {
	var users []User
	err := r.db.WithContext(ctx).Where("login_phone = ?", phone).Order("created_at, id").Find(&users).Error
	return users, err
}

// StudentAvatar returns only the student ID and approved photo version for a
// linked login. The caller checks family membership before exposing it.
func (r *GormRepository) StudentAvatar(ctx context.Context, userID string) (string, string, error) {
	var row struct{ ID, PhotoVersion string }
	err := r.db.WithContext(ctx).Table("students AS s").
		Joins("LEFT JOIN student_photos AS p ON p.student_id=s.id").
		Select("s.id,COALESCE(to_char(p.updated_at,'YYYYMMDDHH24MISSUS'),'') AS photo_version").
		Where("s.user_id=? AND s.status='active'", userID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", "", nil
	}
	return row.ID, row.PhotoVersion, err
}

// FindUserByLoginID finds a student login by its sign-in ID, ignoring case.
func (r *GormRepository) FindUserByLoginID(ctx context.Context, loginID string) (User, error) {
	var user User
	err := r.db.WithContext(ctx).Where("lower(login_id) = lower(?) AND role = 'student'", loginID).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return User{}, ErrNotFound
	}
	return user, err
}

func (r *GormRepository) RecordLoginFailure(ctx context.Context, userID string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&User{}).Where("id = ?", userID).Updates(map[string]any{
			"failed_login_attempts": gorm.Expr("failed_login_attempts + 1"),
			"locked_until":          gorm.Expr("CASE WHEN failed_login_attempts + 1 >= ? THEN ? ELSE locked_until END", MaxLoginFailure, now.Add(LockoutDuration)),
			"updated_at":            now,
		}).Error; err != nil {
			return err
		}
		return audit.Record(tx, &userID, "auth.login_failed", "user", userID, nil)
	})
}

func (r *GormRepository) ClearLoginFailures(ctx context.Context, userID string, now time.Time) error {
	result := r.db.WithContext(ctx).Model(&User{}).Where("id = ? AND (locked_until IS NULL OR locked_until <= ?)", userID, now).Updates(map[string]any{
		"failed_login_attempts": 0,
		"locked_until":          nil,
		"updated_at":            now,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrInvalidCredentials
	}
	return nil
}

func (r *GormRepository) CreateSession(ctx context.Context, session *Session) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(session).Error; err != nil {
			return err
		}
		return audit.Record(tx, &session.UserID, "auth.login", "user", session.UserID, nil)
	})
}

func (r *GormRepository) RotateSession(ctx context.Context, oldHash, csrfHash, newHash, newCSRFHash []byte, expiresAt, now time.Time) (Session, User, error) {
	var session Session
	var user User
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("refresh_hash = ?", oldHash).First(&session).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				// Either the pair the browser kept was superseded a moment
				// ago, and this is the retry that must be let through, or the
				// token was copied and the session goes. Commit either way;
				// an unusable session leaves the caller with ErrInvalidSession.
				accepted, err := rotateSupersededSession(tx, oldHash, csrfHash, newHash, newCSRFHash, expiresAt, now, &session, &user)
				if err != nil {
					return err
				}
				if !accepted {
					session, user = Session{}, User{}
				}
				return nil
			}
			return err
		}
		if session.RevokedAt != nil || !session.ExpiresAt.After(now) || subtle.ConstantTimeCompare(session.CSRFHash, csrfHash) != 1 {
			return ErrInvalidSession
		}
		if err := tx.Where("id = ? AND is_active = true", session.UserID).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrInvalidSession
			}
			return err
		}
		if err := tx.Model(&Session{}).Where("id = ?", session.ID).Updates(map[string]any{
			"refresh_hash": newHash, "csrf_hash": newCSRFHash, "expires_at": expiresAt, "updated_at": now,
		}).Error; err != nil {
			return err
		}
		// Remember the outgoing token so a later replay can be recognised. Entries
		// older than a refresh lifetime belong to tokens that have expired anyway.
		if err := tx.Where("session_id = ? AND rotated_at < ?", session.ID, now.Add(-RefreshLifetime)).Delete(&RefreshHistory{}).Error; err != nil {
			return err
		}
		if err := tx.Create(&RefreshHistory{RefreshHash: oldHash, CSRFHash: csrfHash, SessionID: session.ID, RotatedAt: now}).Error; err != nil {
			return err
		}
		session.RefreshHash, session.CSRFHash, session.ExpiresAt = newHash, newCSRFHash, expiresAt
		return nil
	})
	if err == nil && (session.ID == "" || user.ID == "") {
		return Session{}, User{}, ErrInvalidSession
	}
	return session, user, err
}

// rotateSupersededSession handles a refresh token that matches no current
// session. Inside the grace window the pair a session has just rotated away
// from is honoured exactly once — the cancelled answer that carried its
// replacement never reached the browser, so the person is holding the only
// pair they have — and the session rotates forward to a pair this answer can
// actually deliver. Only digests are stored here, so the superseded pair
// cannot be served again; a new one takes its place. Outside the window, on a
// second use, with the wrong CSRF token, or for another session's token, the
// token was copied and the whole session is revoked.
func rotateSupersededSession(tx *gorm.DB, oldHash, csrfHash, newHash, newCSRFHash []byte, expiresAt, now time.Time, session *Session, user *User) (bool, error) {
	var previous RefreshHistory
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("refresh_hash = ?", oldHash).First(&previous).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// A token this installation never issued, or one whose session is
			// long gone. Nothing to revoke.
			return false, nil
		}
		return false, err
	}
	withinGrace := previous.UsedAt == nil && !previous.RotatedAt.After(now) && now.Sub(previous.RotatedAt) <= RefreshReuseGrace
	samePair := len(previous.CSRFHash) == len(csrfHash) && subtle.ConstantTimeCompare(previous.CSRFHash, csrfHash) == 1
	if !withinGrace || !samePair {
		return false, revokeReplayedSession(tx, previous.SessionID, now)
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", previous.SessionID).First(session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	if session.RevokedAt != nil || !session.ExpiresAt.After(now) {
		return false, nil
	}
	if err := tx.Where("id = ? AND is_active = true", session.UserID).First(user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	// The pair being replaced is the one nobody received; remember it so its
	// late arrival is treated like any other superseded pair.
	if err := tx.Create(&RefreshHistory{RefreshHash: session.RefreshHash, CSRFHash: session.CSRFHash, SessionID: session.ID, RotatedAt: now}).Error; err != nil {
		return false, err
	}
	if err := tx.Model(&RefreshHistory{}).Where("refresh_hash = ?", oldHash).Update("used_at", now).Error; err != nil {
		return false, err
	}
	if err := tx.Model(&Session{}).Where("id = ?", session.ID).Updates(map[string]any{
		"refresh_hash": newHash, "csrf_hash": newCSRFHash, "expires_at": expiresAt, "updated_at": now,
	}).Error; err != nil {
		return false, err
	}
	session.RefreshHash, session.CSRFHash, session.ExpiresAt = newHash, newCSRFHash, expiresAt
	return true, audit.Record(tx, &session.UserID, "auth.refresh_grace_used", "user", session.UserID, map[string]any{"session_id": session.ID})
}

// revokeReplayedSession ends the session a copied refresh token belonged to.
// It is called once the token has been found to be a replay rather than the
// pair a cancelled answer left behind.
func revokeReplayedSession(tx *gorm.DB, sessionID string, now time.Time) error {
	var session Session
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", sessionID).First(&session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if session.RevokedAt != nil {
		return nil
	}
	if err := tx.Model(&Session{}).Where("id = ?", session.ID).Updates(map[string]any{"revoked_at": now, "updated_at": now}).Error; err != nil {
		return err
	}
	return audit.Record(tx, &session.UserID, "auth.refresh_reuse_detected", "user", session.UserID, map[string]any{"session_id": session.ID})
}

func (r *GormRepository) RevokeSession(ctx context.Context, refreshHash, csrfHash []byte, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var session Session
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("refresh_hash = ?", refreshHash).First(&session).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrInvalidSession
			}
			return err
		}
		if session.RevokedAt != nil || !session.ExpiresAt.After(now) || subtle.ConstantTimeCompare(session.CSRFHash, csrfHash) != 1 {
			return ErrInvalidSession
		}
		if err := tx.Model(&Session{}).Where("id = ?", session.ID).Updates(map[string]any{"revoked_at": now, "updated_at": now}).Error; err != nil {
			return err
		}
		return audit.Record(tx, &session.UserID, "auth.logout", "user", session.UserID, nil)
	})
}

func (r *GormRepository) ActiveUserBySession(ctx context.Context, sessionID string, now time.Time) (User, error) {
	var session Session
	if err := r.db.WithContext(ctx).Where("id = ? AND revoked_at IS NULL AND expires_at > ?", sessionID, now).First(&session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return User{}, ErrInvalidSession
		}
		return User{}, err
	}
	var user User
	if err := r.db.WithContext(ctx).Where("id = ? AND is_active = true", session.UserID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return User{}, ErrInvalidSession
		}
		return User{}, err
	}
	return user, nil
}

func (r *GormRepository) CreateUser(ctx context.Context, user *User) error {
	return r.db.WithContext(ctx).Create(user).Error
}

func (r *GormRepository) HasPermission(ctx context.Context, userID, permission string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Table("users AS u").Joins("JOIN role_permissions AS rp ON rp.role_id = u.role").
		Where("u.id = ? AND u.is_active = true AND rp.permission_id = ?", userID, permission).Count(&count).Error
	return count > 0, err
}

func (r *GormRepository) PermissionsForUser(ctx context.Context, userID string) ([]string, error) {
	ids := []string{}
	err := r.db.WithContext(ctx).Table("users AS u").Joins("JOIN role_permissions AS rp ON rp.role_id = u.role").
		Where("u.id = ? AND u.is_active = true", userID).Order("rp.permission_id").Pluck("rp.permission_id", &ids).Error
	return ids, err
}

func (r *GormRepository) FindActiveUser(ctx context.Context, id string) (User, error) {
	var user User
	err := r.db.WithContext(ctx).Where("id = ? AND is_active = true", id).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return User{}, ErrNotFound
	}
	return user, err
}

// ChangePassword replaces the hash only if it still equals the one that was
// verified, then revokes every other session of the user, in one audited
// transaction. It returns the number of sessions revoked.
func (r *GormRepository) ChangePassword(ctx context.Context, userID, keepSessionID, verifiedHash, newHash string, now time.Time) (int64, error) {
	var revoked int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		updated := tx.Model(&User{}).Where("id = ? AND is_active = true AND password_hash = ?", userID, verifiedHash).Updates(map[string]any{
			"password_hash": newHash, "failed_login_attempts": 0, "locked_until": nil, "must_change_password": false, "temporary_password_expires_at": nil, "updated_at": now,
		})
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return ErrInvalidCredentials
		}
		result := tx.Model(&Session{}).Where("user_id = ? AND id <> ? AND revoked_at IS NULL", userID, keepSessionID).Updates(map[string]any{"revoked_at": now, "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		revoked = result.RowsAffected
		return audit.Record(tx, &userID, "user.password_changed", "user", userID, map[string]any{"source": "self_service", "sessions_revoked": revoked})
	})
	return revoked, err
}
