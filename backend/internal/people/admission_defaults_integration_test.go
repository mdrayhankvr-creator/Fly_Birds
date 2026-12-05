package people

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/database"
)

// A bulk admission writes every row in one transaction, so the newest
// students share a created_at to the microsecond. Breaking that tie on the
// random id made "the five most recent admission numbers" an arbitrary five
// of the batch, so after one import the counter suggested the number after a
// different section's — or, when no five shared a prefix, nothing at all.
//
// Here the ids are chosen, so the two orderings disagree: by id the newest
// rows are the two in section 6A, by admission number they are the four in
// 9B. The office means the highest number it has issued.
func TestPostgresSuggestedAdmissionNumberIgnoresTheRandomRowID(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AUTH_TEST_DATABASE_URL is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	defer tx.Rollback()
	insert := func(query string, args ...any) string {
		t.Helper()
		var id string
		if err := tx.Raw(query, args...).Row().Scan(&id); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return id
	}
	unique := fmt.Sprintf("%d", time.Now().UnixNano())
	actor := insert("INSERT INTO users(email,password_hash,role,display_name) VALUES (?,?,'admin','Office') RETURNING id",
		"defaults-"+unique+"@example.test", "unused")
	session := insert("INSERT INTO academic_sessions(name,start_date,end_date,is_active) VALUES ('2193','2193-01-01','2193-12-31',false) RETURNING id")
	classSix := insert("INSERT INTO academic_classes(name,display_order) VALUES (?,6) RETURNING id", "Six "+unique)
	classNine := insert("INSERT INTO academic_classes(name,display_order) VALUES (?,9) RETURNING id", "Nine "+unique)
	sectionSixA := insert("INSERT INTO academic_sections(session_id,class_id,name,code) VALUES (?,?,'A','6A') RETURNING id", session, classSix)
	sectionNineB := insert("INSERT INTO academic_sections(session_id,class_id,name,code) VALUES (?,?,'B','9B') RETURNING id", session, classNine)
	prefix := "ADM-" + unique[len(unique)-6:] + "-"
	// Every row of the import carries the same instant.
	stamp := time.Now().UTC()
	pupil := func(id, number, class, section string, roll int) {
		t.Helper()
		insert(`INSERT INTO students(id,admission_no,name_en,roll_no,session_id,class_id,section_id,status,created_at)
VALUES (?::uuid,?,?,?,?,?,?,'active',?) RETURNING id`,
			id, prefix+number, "Pupil "+number, roll, session, class, section, stamp)
	}
	// The highest ids, and the lowest admission numbers.
	pupil("ffffffff-ffff-4fff-8fff-ffffffffffff", "6A01", classSix, sectionSixA, 1)
	pupil("eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", "6A02", classSix, sectionSixA, 2)
	// The lowest ids, and the highest admission numbers.
	for roll := 1; roll <= 4; roll++ {
		pupil(fmt.Sprintf("00000000-0000-4000-8000-00000000000%d", roll), fmt.Sprintf("9B0%d", roll), classNine, sectionNineB, roll)
	}

	repo := &GormRepository{db: tx}
	office := Actor{ID: actor, Role: "admin"}
	defaults, err := repo.AdmissionDefaults(ctx, office, sectionNineB)
	if err != nil {
		t.Fatal(err)
	}
	want := prefix + "9B05"
	if defaults.AdmissionNo != want {
		t.Fatalf("suggested %q, want %q: the suggestion follows the random row id instead of the highest number issued", defaults.AdmissionNo, want)
	}
	if defaults.NextRoll != 5 {
		t.Fatalf("next roll %d, want 5", defaults.NextRoll)
	}
	// Asked again with nothing changed, the counter says the same thing.
	again, err := repo.AdmissionDefaults(ctx, office, sectionNineB)
	if err != nil {
		t.Fatal(err)
	}
	if again.AdmissionNo != defaults.AdmissionNo {
		t.Fatalf("the suggestion changed between two identical requests: %q then %q", defaults.AdmissionNo, again.AdmissionNo)
	}
}
