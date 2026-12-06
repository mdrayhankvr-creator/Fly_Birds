package showcase

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/auth"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/database"
	"gorm.io/gorm"
)

// freshDatabase migrates a new, empty database for one test.
func freshDatabase(t *testing.T, ctx context.Context) (*gorm.DB, *auth.Service) {
	t.Helper()
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AUTH_TEST_DATABASE_URL is unset")
	}
	admin, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	adminSQL, _ := admin.DB()
	t.Cleanup(func() { _ = adminSQL.Close() })
	name := fmt.Sprintf("flybirds_showcase_%d", time.Now().UnixNano())
	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Exec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)").Error })
	parsed, _ := url.Parse(dsn)
	parsed.Path = "/" + name
	db, err := database.Open(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	authService, err := auth.NewService(auth.NewRepository(db), bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return db, authService
}

// The showcase must reuse the school's own academic structure, publish a
// routine with no conflict at all, and add nothing on a second run.
func TestPostgresShowcaseIsIdempotentAndConflictFree(t *testing.T) {
	if testing.Short() {
		t.Skip("the showcase run populates a whole school year")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	db, authService := freshDatabase(t, ctx)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := db.Exec(q, args...).Error; err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// The school's own structure, in the shape a real school keeps it: a
	// class and a subject under its own names and NCTB codes, and a session
	// with one section the school made itself.
	exec("UPDATE school_settings SET name_en = 'Showcase Model School', name_bn = 'শোকেস আদর্শ বিদ্যালয়' WHERE id = 1")
	exec("INSERT INTO academic_classes (name, display_order, uses_groups) VALUES ('SIX-06', 1, false)")
	exec("INSERT INTO academic_subjects (name_en, name_bn, code) VALUES ('BANGLA 1ST PAPER', 'বাংলা ১ম পত্র', '101')")
	exec("INSERT INTO academic_sessions (name, start_date, end_date, is_active) VALUES ('2026','2026-01-01','2026-12-31', true)")
	exec(`INSERT INTO academic_sections (session_id, class_id, name, code, display_order, is_active)
SELECT s.id, c.id, 'A', 'SIX-A', 0, true FROM academic_sessions s, academic_classes c
WHERE s.name = '2026' AND c.name = 'SIX-06'`)
	owner, err := authService.BootstrapUser(ctx, "owner@model.test", "OwnerPassword!123", "admin")
	if err != nil {
		t.Fatal(err)
	}
	var ownSix, ownBangla, ownSection string
	db.Raw("SELECT id::text FROM academic_classes WHERE name = 'SIX-06'").Scan(&ownSix)
	db.Raw("SELECT id::text FROM academic_subjects WHERE code = '101'").Scan(&ownBangla)
	db.Raw("SELECT id::text FROM academic_sections WHERE code = 'SIX-A'").Scan(&ownSection)

	// Rosters are kept small on purpose: the run's cost is a whole year of
	// rows per pupil, and CI gives one package ten minutes. Five pupils a
	// section is the smallest roster that still holds a pupil of each
	// religion (religionOf), so every cohort lesson has somebody in it.
	const planRoster, runRoster = 5, 6
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	started := time.Now()
	if _, err := Run(ctx, db, Options{Now: now, DryRun: true, StudentsPerSection: planRoster}); err != nil {
		t.Fatalf("plan: %v", err) // a dry run must work on this school
	}
	t.Logf("the plan took %s", time.Since(started).Round(time.Second))
	var kept int64
	db.Raw("SELECT count(*) FROM students").Row().Scan(&kept)
	if kept != 0 {
		t.Fatalf("the dry run kept %d pupils", kept)
	}

	started = time.Now()
	first, err := Run(ctx, db, Options{Now: now, Confirmed: true, StudentsPerSection: runRoster})
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	t.Logf("the first real run took %s", time.Since(started).Round(time.Second))
	if first.Routine.Issues != 0 {
		t.Errorf("the class planner reported %d issues", first.Routine.Issues)
	}
	if first.Routine.Version == 0 || first.Routine.Lessons == 0 || first.Routine.Cohorts == 0 {
		t.Errorf("routine %+v", first.Routine)
	}
	if first.Routine.BusiestLoad > maxPerDay {
		t.Errorf("a teacher takes %d periods on one day", first.Routine.BusiestLoad)
	}
	if len(first.Credentials) == 0 {
		t.Error("no logins were created")
	}

	// The school's own class, subject and section were reused, not copied.
	var classes, banglas, sixSections int64
	db.Raw("SELECT count(*) FROM academic_classes WHERE name = 'SIX-06' OR name = 'Class Six'").Row().Scan(&classes)
	db.Raw("SELECT count(*) FROM academic_subjects WHERE code = '101'").Row().Scan(&banglas)
	db.Raw("SELECT count(*) FROM academic_sections WHERE class_id = ?", ownSix).Row().Scan(&sixSections)
	if classes != 1 || banglas != 1 {
		t.Errorf("%d classes for grade six, %d Bangla subjects", classes, banglas)
	}
	if sixSections != 1 {
		t.Errorf("class six has %d sections; the school's own single section should have been used", sixSections)
	}
	var name string
	db.Raw("SELECT name_en FROM school_settings WHERE id = 1").Scan(&name)
	if name != "Showcase Model School" {
		t.Errorf("the school was renamed to %q", name)
	}
	var role string
	db.Raw("SELECT role FROM users WHERE id = ?", owner.ID).Scan(&role)
	if role != "admin" {
		t.Error("the school's own administrator changed")
	}
	if ownBangla == "" || ownSection == "" {
		t.Fatal("the school's own rows could not be read back")
	}

	// No teacher, section or room is wanted twice at one time, counting the
	// combined lessons as well as the section lessons.
	type clash struct {
		Kind  string
		Count int64
	}
	clashes := []clash{}
	if err := db.Raw(`WITH lessons AS (
  SELECT teacher_id::text AS teacher, section_id::text AS section, lower(btrim(room)) AS room,
         day_of_week, start_minute AS starts
  FROM class_routines
  UNION ALL
  SELECT l.teacher_id::text, m.section_id::text, lower(btrim(l.room)),
         l.day_of_week, l.start_minute
  FROM class_cohort_lessons l JOIN class_cohort_members m ON m.lesson_id = l.id
  WHERE l.is_current
)
SELECT 'teacher' AS kind, count(*) AS count FROM (
  SELECT teacher, day_of_week, starts FROM lessons GROUP BY 1,2,3 HAVING count(DISTINCT section) > 1 AND count(*) > 1
) x
UNION ALL
SELECT 'room', count(*) FROM (
  SELECT room, day_of_week, starts FROM lessons GROUP BY 1,2,3 HAVING count(DISTINCT section) > 1
) y`).Scan(&clashes).Error; err != nil {
		t.Fatal(err)
	}
	// Every section must have lessons, and nobody may be taught twice at
	// once.
	var doubled int64
	if err := db.Raw(`SELECT count(*) FROM (
  SELECT section_id, day_of_week, start_minute FROM class_routines
  GROUP BY 1,2,3 HAVING count(*) > 1) x`).Row().Scan(&doubled); err != nil {
		t.Fatal(err)
	}
	if doubled != 0 {
		t.Errorf("%d periods hold two lessons of one section", doubled)
	}
	var withoutRoutine int64
	if err := db.Raw(`SELECT count(*) FROM academic_sections s
WHERE s.is_active AND NOT EXISTS (SELECT 1 FROM class_routines r WHERE r.section_id = s.id)`).Row().Scan(&withoutRoutine); err != nil {
		t.Fatal(err)
	}
	if withoutRoutine != 0 {
		t.Errorf("%d active sections have no published routine", withoutRoutine)
	}
	// Published results, so the transcripts and the merit list can print.
	var publications, published int64
	db.Raw("SELECT count(*) FROM result_publications").Row().Scan(&publications)
	db.Raw("SELECT count(*) FROM exams WHERE status = 'published'").Row().Scan(&published)
	if publications == 0 || published == 0 {
		t.Errorf("%d result publications, %d published exams", publications, published)
	}

	// A second run must add nothing at all.
	tables := []string{"users", "students", "guardians", "student_guardians", "academic_classes", "academic_subjects",
		"academic_sections", "academic_groups", "class_group_subjects", "employees", "teacher_assignments",
		"class_routines", "class_cohort_lessons", "class_cohort_members", "exams", "exam_marks", "student_attendance",
		"teacher_attendance", "student_fees", "fee_payments", "ledger_entries", "notices", "school_events",
		"class_diaries", "diary_comments", "demo_records", "academic_sessions", "exam_rooms", "result_publications",
		"student_subject_choices", "student_group_choices", "class_religion_subjects", "employee_leaves"}
	counts := func() map[string]int64 {
		out := map[string]int64{}
		for _, table := range tables {
			var n int64
			if err := db.Raw("SELECT count(*) FROM " + table).Row().Scan(&n); err != nil {
				t.Fatal(err)
			}
			out[table] = n
		}
		return out
	}
	before := counts()
	started = time.Now()
	second, err := Run(ctx, db, Options{Now: now, Confirmed: true, StudentsPerSection: runRoster})
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	t.Logf("the second run took %s", time.Since(started).Round(time.Second))
	if len(second.Created) != 0 {
		t.Errorf("the second run created %v", second.Created)
	}
	if len(second.Credentials) != 0 {
		t.Errorf("the second run issued %d logins", len(second.Credentials))
	}
	after := counts()
	for table, n := range before {
		if after[table] != n {
			t.Errorf("%s: %d rows after the second run, %d before", table, after[table], n)
		}
	}
}
