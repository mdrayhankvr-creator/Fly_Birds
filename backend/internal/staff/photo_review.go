package staff

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/audit"
	"gorm.io/gorm"
)

// Staff photo approval. A photo an employee sets for themselves goes into use
// at once, which is how this school's staff photos have always worked, unless
// the school has turned approval on; then the photo waits here until the head
// teacher or the administrator looks at it. Only approval copies it into
// employee_photos, the live photo that every avatar and every document reads,
// so nothing shows a photo nobody has agreed to.
//
// Two changes never wait: an administrator setting or removing any employee's
// photo, which is the office correcting a record, and a reviewer's own photo,
// because waiting for themselves to approve it would say nothing.

// ErrNotPending means no staff photo is waiting for review.
var ErrNotPending = errors.New("no staff photo is waiting for review")

// MaxPhotoReasonRunes is the longest rejection reason a reviewer may write.
const MaxPhotoReasonRunes = 300

// PhotoState is what an employee's own photo is doing, and whether this
// school asks for approval at all.
type PhotoState struct {
	EmployeeID    string     `json:"employee_id"`
	NeedsApproval bool       `json:"needs_approval"`
	Status        string     `json:"status"` // "", pending, approved or rejected
	Reason        string     `json:"reason"`
	SubmittedAt   *time.Time `json:"submitted_at"`
	ReviewedAt    *time.Time `json:"reviewed_at"`
	HasPhoto      bool       `json:"has_photo"`
}

// PhotoReview is one staff photo waiting for a reviewer.
type PhotoReview struct {
	EmployeeID  string    `json:"employee_id"`
	NameEN      string    `json:"name_en"`
	NameBN      string    `json:"name_bn"`
	Designation string    `json:"designation"`
	Kind        string    `json:"kind"`
	SubmittedAt time.Time `json:"submitted_at"`
	HasPhoto    bool      `json:"has_photo"`
}

// PhotoReviews holds the waiting staff photos. It talks to the database
// directly, as the student photo submissions do, so the profile repository
// stays about profiles.
type PhotoReviews struct{ db *gorm.DB }

func NewPhotoReviews(db *gorm.DB) *PhotoReviews { return &PhotoReviews{db: db} }

// MayReview says whether a role approves staff photos. The routes carry the
// permission; the service keeps its own answer because it also decides whose
// photo may skip the queue.
func MayReview(role string) bool { return role == "admin" || role == "head_teacher" }

func approvalOn(tx *gorm.DB) (bool, error) {
	var on bool
	err := tx.Raw("SELECT staff_photo_approval FROM school_settings WHERE id = 1").Scan(&on).Error
	return on, err
}

// ApprovalRequired says whether a photo this viewer has just set for this
// employee has to wait for a reviewer.
func (p *PhotoReviews) ApprovalRequired(ctx context.Context, v Viewer, own bool) (bool, error) {
	if !own || MayReview(v.Role) {
		return false, nil
	}
	return approvalOn(p.db.WithContext(ctx))
}

// State is what the employee's photo is doing, for the employee themselves or
// for a reviewer opening their profile.
func (p *PhotoReviews) State(ctx context.Context, id string) (PhotoState, error) {
	if !uuid.MatchString(id) {
		return PhotoState{}, ErrInvalid
	}
	db := p.db.WithContext(ctx)
	out := PhotoState{EmployeeID: id}
	var err error
	if out.NeedsApproval, err = approvalOn(db); err != nil {
		return out, err
	}
	var row struct {
		Status                  string
		Reason                  string
		SubmittedAt, ReviewedAt *time.Time
	}
	if err := db.Raw("SELECT status, reason, submitted_at, reviewed_at FROM employee_photo_submissions WHERE employee_id = ?", id).Scan(&row).Error; err != nil {
		return out, err
	}
	out.Status, out.Reason, out.SubmittedAt, out.ReviewedAt = row.Status, row.Reason, row.SubmittedAt, row.ReviewedAt
	err = db.Raw("SELECT EXISTS (SELECT 1 FROM employee_photos WHERE employee_id = ?)", id).Scan(&out.HasPhoto).Error
	return out, err
}

// Submit stores a processed photo for review, replacing any photo of this
// employee that was already waiting or was turned down.
func (p *PhotoReviews) Submit(ctx context.Context, v Viewer, id string, content []byte) error {
	if !uuid.MatchString(v.ID) || !uuid.MatchString(id) || len(content) == 0 {
		return ErrInvalid
	}
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO employee_photo_submissions (employee_id, status, content, reason, submitted_by, submitted_at, reviewed_by, reviewed_at)
VALUES (?, 'pending', ?, '', ?, now(), NULL, NULL)
ON CONFLICT (employee_id) DO UPDATE SET status = 'pending', content = EXCLUDED.content, reason = '', submitted_by = EXCLUDED.submitted_by,
  submitted_at = now(), reviewed_by = NULL, reviewed_at = NULL`, id, content, v.ID).Error; err != nil {
			return err
		}
		return audit.Record(tx, &v.ID, "staff.photo_submitted", "employee", id, map[string]any{"bytes": len(content)})
	})
}

// Clear drops whatever was waiting, because the photo in use has just been
// set or removed by hand and the waiting one is answered by that.
func (p *PhotoReviews) Clear(ctx context.Context, id string) error {
	if !uuid.MatchString(id) {
		return ErrInvalid
	}
	return p.db.WithContext(ctx).Exec("DELETE FROM employee_photo_submissions WHERE employee_id = ? AND status <> 'approved'", id).Error
}

// Image is a waiting photo: the employee's own, or one a reviewer is looking at.
func (p *PhotoReviews) Image(ctx context.Context, id string) ([]byte, error) {
	if !uuid.MatchString(id) {
		return nil, ErrInvalid
	}
	var content []byte
	err := p.db.WithContext(ctx).Raw("SELECT content FROM employee_photo_submissions WHERE employee_id = ? AND content IS NOT NULL", id).Row().Scan(&content)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && len(content) == 0) {
		return nil, ErrNotFound
	}
	return content, err
}

// Pending lists the staff photos waiting for review, oldest first.
func (p *PhotoReviews) Pending(ctx context.Context, v Viewer) ([]PhotoReview, error) {
	if !uuid.MatchString(v.ID) {
		return nil, ErrInvalid
	}
	if !MayReview(v.Role) {
		return nil, ErrForbidden
	}
	out := []PhotoReview{}
	err := p.db.WithContext(ctx).Raw(`SELECT e.id AS employee_id, e.name_en, e.name_bn, e.designation, e.kind, s.submitted_at,
  EXISTS (SELECT 1 FROM employee_photos ph WHERE ph.employee_id = e.id) AS has_photo
FROM employee_photo_submissions s
JOIN employees e ON e.id = s.employee_id
WHERE s.status = 'pending' AND e.is_active
ORDER BY s.submitted_at, e.name_en
LIMIT 200`).Scan(&out).Error
	return out, err
}

// Approve puts the waiting photo into use and keeps no other copy of it.
func (p *PhotoReviews) Approve(ctx context.Context, v Viewer, id string) error {
	if !uuid.MatchString(v.ID) || !uuid.MatchString(id) {
		return ErrInvalid
	}
	if !MayReview(v.Role) {
		return ErrForbidden
	}
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var content []byte
		err := tx.Raw("SELECT content FROM employee_photo_submissions WHERE employee_id = ? AND status = 'pending' FOR UPDATE", id).Row().Scan(&content)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotPending
		}
		if err != nil {
			return err
		}
		_, version, err := ProcessPhoto("image/jpeg", content)
		if err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO employee_photos (employee_id, content, version, updated_by, updated_at) VALUES (?, ?, ?, ?, now())
ON CONFLICT (employee_id) DO UPDATE SET content = EXCLUDED.content, version = EXCLUDED.version, updated_by = EXCLUDED.updated_by, updated_at = now()`,
			id, content, version, v.ID).Error; err != nil {
			return err
		}
		if err := tx.Exec("UPDATE employee_photo_submissions SET status = 'approved', content = NULL, reason = '', reviewed_by = ?, reviewed_at = now() WHERE employee_id = ?", v.ID, id).Error; err != nil {
			return err
		}
		return audit.Record(tx, &v.ID, "staff.photo_approved", "employee", id, map[string]any{"bytes": len(content), "version": version})
	})
}

// Reject turns the waiting photo down with a reason the employee sees.
func (p *PhotoReviews) Reject(ctx context.Context, v Viewer, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if !uuid.MatchString(v.ID) || !uuid.MatchString(id) || reason == "" || utf8.RuneCountInString(reason) > MaxPhotoReasonRunes || strings.ContainsRune(reason, 0) {
		return ErrInvalid
	}
	if !MayReview(v.Role) {
		return ErrForbidden
	}
	return p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Exec("UPDATE employee_photo_submissions SET status = 'rejected', reason = ?, reviewed_by = ?, reviewed_at = now() WHERE employee_id = ? AND status = 'pending'", reason, v.ID, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotPending
		}
		return audit.Record(tx, &v.ID, "staff.photo_rejected", "employee", id, map[string]any{"reason": reason})
	})
}
