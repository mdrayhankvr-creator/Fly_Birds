// Package showcase fills a school with one realistic, fictional Bangladeshi
// school year so every role's screens can be demonstrated by clicking around.
//
// It is additive and idempotent. Every row it creates is recorded in
// demo_records (the marking table cmd/seed-demo already uses) under a stable
// "show/…" reference, so a second run finds the reference and adds nothing
// twice. It never updates or deletes a row it did not create: the school
// identity, the public page, existing administrators and anything real are
// left exactly as they are.
//
// Everything goes through the ordinary services, so the data passes the same
// validation the user interface applies: the class routine is built with the
// professional class planner (which refuses teacher, section and room
// conflicts), results are approved and published through the exams review
// workflow, and staff and student logins are issued by the staff and people
// services, which hash the one-time password and never store it in plain text.
package showcase

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
)

// Dhaka is the school's time zone; dates are the school's local dates.
var Dhaka = time.FixedZone("Asia/Dhaka", 6*3600)

// Domain is the login domain of every account this package creates. It is
// the address reserved for documentation and testing, so no mail can leave.
const Domain = "demo.flybirds.test"

// SessionName is the academic year this package populates.
const SessionName = "2026"

var (
	// ErrNoAdministrator: the school has no active administrator to act as.
	ErrNoAdministrator = errors.New("the school has no active administrator")
	// ErrNotConfirmed: a real run was asked for without confirmation.
	ErrNotConfirmed = errors.New("a real run must be confirmed")
)

// Options controls one run.
type Options struct {
	// Now is the reference date; the school year is laid out around it.
	Now time.Time
	// DryRun does the whole run inside a transaction and rolls it back, so
	// the counts are exact and nothing is kept. No credentials are returned.
	DryRun bool
	// Confirmed must be true for a run that keeps its work.
	Confirmed bool
	// StudentsPerSection is the target roster size: 1 to 60 here, because a
	// test fills a school faster with eight pupils a section; the command
	// itself only offers 25 to 30.
	StudentsPerSection int
}

// Inventory is what the school already had before the run: the read-only
// inspection the wrapper shows before asking to go ahead.
type Inventory struct {
	School       string `json:"school"`
	Session      string `json:"session"`
	Classes      int    `json:"classes"`
	Sections     int    `json:"sections"`
	Subjects     int    `json:"subjects"`
	Staff        int    `json:"staff"`
	Teachers     int    `json:"teachers"`
	Students     int    `json:"students"`
	Guardians    int    `json:"guardians"`
	Routines     int    `json:"routine_lessons"`
	CohortsLive  int    `json:"routine_cohort_lessons"`
	Exams        int    `json:"exams"`
	ExamTerms    int    `json:"exam_terms"`
	Notices      int    `json:"notices"`
	Attendance   int    `json:"attendance_records"`
	Fees         int    `json:"student_fees"`
	Diaries      int    `json:"class_diaries"`
	Rooms        int    `json:"rooms"`
	ShowcaseRows int    `json:"showcase_rows"`
	Admins       int    `json:"active_administrators"`
}

// Credential is one login this run created, with the one-time password that
// exists only in the run's answer. It is written to the encrypted
// credentials file and never printed, logged or audited.
type Credential struct {
	Kind      string    `json:"kind"` // staff or student
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	LoginID   string    `json:"login_id"`
	Email     string    `json:"email,omitempty"`
	Password  string    `json:"one_time_password"`
	ExpiresAt time.Time `json:"expires_at"`
	Class     string    `json:"class,omitempty"`
	Section   string    `json:"section,omitempty"`
	Note      string    `json:"note,omitempty"`
}

// Report is what one run did.
type Report struct {
	DryRun      bool           `json:"dry_run"`
	Before      Inventory      `json:"before"`
	After       Inventory      `json:"after"`
	Created     map[string]int `json:"created"`
	Steps       []string       `json:"steps"`
	Notes       []string       `json:"notes"`
	Credentials []Credential   `json:"-"`
	Session     string         `json:"session"`
	Routine     RoutineReport  `json:"routine"`
}

// RoutineReport describes the published class routine.
type RoutineReport struct {
	Version     int `json:"published_version"`
	Lessons     int `json:"section_lessons"`
	Cohorts     int `json:"combined_lessons"`
	Issues      int `json:"planner_issues"`
	BusiestLoad int `json:"busiest_teacher_periods_per_day"`
}

// Counted returns the created counts in a stable order.
func (r Report) Counted() [][2]any {
	keys := make([]string, 0, len(r.Created))
	for k, n := range r.Created {
		if n == 0 {
			continue // a service that was asked and had nothing to add
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([][2]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, [2]any{k, r.Created[k]})
	}
	return out
}

// tables maps a demo_records kind to the table the recorded row lives in, so
// a reference whose row was deleted since is created again rather than
// pointing at nothing.
var tables = map[string]string{
	"user":          "users",
	"session":       "academic_sessions",
	"class":         "academic_classes",
	"subject":       "academic_subjects",
	"section":       "academic_sections",
	"group":         "academic_groups",
	"employee":      "employees",
	"student":       "students",
	"guardian":      "guardians",
	"room":          "exam_rooms",
	"exam_term":     "exam_terms",
	"blueprint":     "blueprint_versions",
	"notice":        "notices",
	"event":         "school_events",
	"diary":         "class_diaries",
	"diary_comment": "diary_comments",
	"fee_category":  "fee_categories",
	"fee_structure": "fee_structures",
	"payment":       "fee_payments",
	"assignment":    "teacher_assignments",
	"routine_plan":  "class_routine_plan_versions",
	"exam_routine":  "routine_versions",
	"ledger":        "ledger_entries",
	"class_teacher": "section_class_teachers",
	"leave":         "employee_leaves",
}

// run holds one run's state.
type run struct {
	ctx    context.Context
	tx     *gorm.DB
	opt    Options
	admin  string
	today  time.Time
	report Report
	svc    services
	plan   *schoolPlan
	alloc  *allocation
}

// stableUUID derives a repeatable UUID from a reference, for the idempotency
// keys the admission and payment services take.
func stableUUID(ref string) string {
	h := md5.Sum([]byte("flybirds-showcase:" + ref))
	h[6] = (h[6] & 0x0f) | 0x30
	h[8] = (h[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// ref prefixes every reference, so the rows this package records are plainly
// its own and can be told apart from cmd/seed-demo's.
func ref(parts ...string) string {
	out := "show"
	for _, p := range parts {
		out += "/" + p
	}
	return out
}

// ensure returns the row recorded for (kind, reference), creating it when the
// record is missing or its row was deleted since. The created row is recorded
// in demo_records, which marks it as showcase data.
func (r *run) ensure(kind, reference string, create func() (string, error)) (string, error) {
	if _, ok := tables[kind]; !ok {
		return "", fmt.Errorf("showcase: unknown record kind %q", kind)
	}
	var id string
	err := r.tx.Raw("SELECT record_id::text FROM demo_records WHERE kind = ? AND ref = ?", kind, reference).Row().Scan(&id)
	if err == nil && id != "" {
		var exists bool
		if err := r.tx.Raw("SELECT EXISTS (SELECT 1 FROM "+tables[kind]+" WHERE id = ?)", id).Row().Scan(&exists); err != nil {
			return "", err
		}
		if exists {
			return id, nil
		}
	}
	id, err = create()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", kind, reference, err)
	}
	if id == "" {
		return "", fmt.Errorf("%s %s: no record id", kind, reference)
	}
	if err := r.tx.Exec(`INSERT INTO demo_records (kind, ref, record_id) VALUES (?, ?, ?)
ON CONFLICT (kind, ref) DO UPDATE SET record_id = EXCLUDED.record_id, created_at = now()`, kind, reference, id).Error; err != nil {
		return "", err
	}
	r.report.Created[kind]++
	return id, nil
}

// recorded returns the id recorded for a reference, or "" when there is none.
func (r *run) recorded(kind, reference string) (string, error) {
	var id string
	err := r.tx.Raw("SELECT record_id::text FROM demo_records WHERE kind = ? AND ref = ?", kind, reference).Row().Scan(&id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil && err.Error() == "sql: no rows in result set" {
		return "", nil
	}
	return id, err
}

func (r *run) scan(dst any, query string, args ...any) error {
	return r.tx.Raw(query, args...).Row().Scan(dst)
}

func (r *run) step(name string) { r.report.Steps = append(r.report.Steps, name) }

func (r *run) note(format string, args ...any) {
	r.report.Notes = append(r.report.Notes, fmt.Sprintf(format, args...))
}

// Run inspects the school and adds whatever a complete year needs. With
// Options.DryRun the whole run happens in a transaction that is rolled back,
// so the reported counts are exact and nothing is kept.
func Run(ctx context.Context, db *gorm.DB, opt Options) (Report, error) {
	if !opt.DryRun && !opt.Confirmed {
		return Report{}, ErrNotConfirmed
	}
	if opt.Now.IsZero() {
		opt.Now = time.Now()
	}
	if opt.StudentsPerSection == 0 {
		opt.StudentsPerSection = studentsPerSection
	}
	if opt.StudentsPerSection < 1 || opt.StudentsPerSection > 60 {
		return Report{}, fmt.Errorf("showcase: students per section must be 1 to 60")
	}
	local := opt.Now.In(Dhaka)
	r := &run{
		ctx:   ctx,
		opt:   opt,
		today: time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC),
		report: Report{
			DryRun:  opt.DryRun,
			Created: map[string]int{},
			Steps:   []string{},
			Notes:   []string{},
		},
	}
	before, err := Inspect(ctx, db)
	if err != nil {
		return Report{}, err
	}
	r.report.Before = before
	if before.Admins == 0 {
		return Report{}, ErrNoAdministrator
	}

	tx := db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return Report{}, tx.Error
	}
	committed := false
	defer func() {
		if !committed {
			tx.Rollback()
		}
	}()
	r.tx = tx
	r.svc = newServices(tx)
	if err := r.scan(&r.admin, `SELECT id::text FROM users WHERE role = 'admin' AND is_active
ORDER BY created_at, id LIMIT 1`); err != nil {
		return Report{}, err
	}

	if err := r.build(); err != nil {
		return r.report, err
	}
	// A service that was asked and had nothing to add leaves its kind at
	// zero. A report should say what the run created, so those go.
	for kind, n := range r.report.Created {
		if n == 0 {
			delete(r.report.Created, kind)
		}
	}
	after, err := inspect(tx)
	if err != nil {
		return r.report, err
	}
	r.report.After = after
	r.report.Session = SessionName
	if opt.DryRun {
		// The rollback in the deferred function discards everything,
		// including the one-time passwords generated along the way.
		r.report.Credentials = nil
		return r.report, nil
	}
	if err := tx.Commit().Error; err != nil {
		return r.report, err
	}
	committed = true
	return r.report, nil
}

// build runs the steps in order. Each step is additive and idempotent.
func (r *run) build() error {
	steps := []struct {
		name string
		fn   func() error
	}{
		{"academic structure", r.academic},
		{"staff and logins", r.staff},
		{"students, guardians and logins", r.students},
		{"subject and group choices", r.choices},
		{"recorded choices read back", r.fourthOf},
		{"class routine", r.routine},
		{"attendance", r.attendance},
		{"fees", r.fees},
		{"notices and events", r.notices},
		{"class diary", r.diary},
		{"half yearly results", r.results},
		{"annual exam routine and admit cards", r.annual},
	}
	for _, s := range steps {
		if err := s.fn(); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		if err := r.settled(); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		if err := r.analysed(); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		r.step(s.name)
	}
	return nil
}

// settled asks the database for the rules it holds back until a transaction
// commits — the constraint triggers that guard a pupil against an enrolment,
// and a group choice against a published result.
//
// A whole school year is one transaction, so without this the first word of a
// broken rule would come an hour in, with nothing to say which step broke it,
// and a plan would never hear it at all: a rollback does not fire a deferred
// trigger. Checked after every step, the step that wrote the rows answers for
// them, in a plan as much as in a real run. The checks then go back to being
// deferred, because the services write a pupil and that pupil's enrolment in
// two statements and the database is entitled to see only the pair.
// analysed gives the query planner the statistics for the rows this run has
// just written.
//
// A whole year is one transaction, so autovacuum cannot see any of it: on a
// school migrated from nothing the planner goes on estimating a handful of
// rows per table, and the services' own queries — the exam routine's, above
// all — choose plans that take minutes instead of seconds. ANALYZE inside the
// transaction sees the transaction's rows, costs a second or two, and is
// rolled back with everything else in a plan.
func (r *run) analysed() error {
	return r.tx.Exec(`ANALYZE`).Error
}

func (r *run) settled() error {
	if err := r.tx.Exec(`SET CONSTRAINTS ALL IMMEDIATE`).Error; err != nil {
		return err
	}
	return r.tx.Exec(`SET CONSTRAINTS ALL DEFERRED`).Error
}
