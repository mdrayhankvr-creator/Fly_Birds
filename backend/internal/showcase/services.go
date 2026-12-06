package showcase

import (
	"context"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/academic"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/academicsessions"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/attendance"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/blueprints"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/classteacher"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/diary"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/exams"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/fees"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/notices"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/people"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/routine"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/school"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/staff"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/users"
	"gorm.io/gorm"
)

// services are the ordinary application services, built on the run's
// transaction so a dry run can roll everything back. Using them means the
// showcase data passes exactly the validation the user interface applies.
type services struct {
	sessions   *academicsessions.Service
	academic   *academic.Service
	sections   *academic.SectionService
	school     *school.Service
	staff      *staff.Service
	users      *users.Service
	people     *people.Service
	classTeach *classteacher.Service
	planner    *routine.ClassPlannerService
	terms      *routine.TermService
	admit      *routine.AdmitService
	exams      *exams.Service
	blueprints *blueprints.Service
	results    *exams.Results
	attendance *attendance.StudentService
	teacherAtt *attendance.Service
	fees       *fees.Service
	notices    *notices.Service
	diary      *diary.Service
}

func newServices(tx *gorm.DB) services {
	examService := exams.NewService(exams.NewRepository(tx))
	return services{
		sessions:   academicsessions.NewService(academicsessions.NewRepository(tx)),
		academic:   academic.NewService(academic.NewRepository(tx)),
		sections:   academic.NewSectionService(academic.NewSectionRepository(tx)),
		school:     school.NewService(school.NewRepository(tx)),
		staff:      staff.NewService(staff.NewRepository(tx)),
		users:      users.NewService(users.NewRepository(tx)),
		people:     people.NewService(people.NewRepository(tx)),
		classTeach: classteacher.NewService(tx),
		planner:    routine.NewClassPlannerService(tx),
		terms:      routine.NewTermService(routine.NewTermRepository(tx)),
		admit:      routine.NewAdmitService(tx),
		exams:      examService,
		blueprints: examService.Blueprints(),
		results:    examService.Results(),
		attendance: attendance.NewStudentService(attendance.NewStudentRepository(tx)),
		teacherAtt: attendance.NewService(attendance.NewRepository(tx)),
		fees:       fees.NewService(fees.NewRepository(tx), fees.SimulationGateway{}, fees.ServiceOptions{}),
		notices:    notices.NewService(notices.NewRepository(tx)),
		diary:      diary.NewService(diary.NewRepository(tx)),
	}
}

// Inspect reads what the school already has. It changes nothing and is what
// the wrapper shows before asking whether to go ahead.
func Inspect(ctx context.Context, db *gorm.DB) (Inventory, error) {
	return inspect(db.WithContext(ctx))
}

func inspect(tx *gorm.DB) (Inventory, error) {
	var in Inventory
	counts := []struct {
		into  *int
		query string
	}{
		{&in.Classes, "SELECT count(*) FROM academic_classes WHERE is_active"},
		{&in.Sections, "SELECT count(*) FROM academic_sections WHERE is_active"},
		{&in.Subjects, "SELECT count(*) FROM academic_subjects WHERE is_active"},
		{&in.Staff, "SELECT count(*) FROM employees WHERE is_active"},
		{&in.Teachers, "SELECT count(*) FROM employees WHERE is_active AND kind = 'teacher'"},
		{&in.Students, "SELECT count(*) FROM students WHERE status = 'active'"},
		{&in.Guardians, "SELECT count(*) FROM guardians"},
		{&in.Routines, "SELECT count(*) FROM class_routines"},
		{&in.CohortsLive, "SELECT count(*) FROM class_cohort_lessons WHERE is_current"},
		{&in.Exams, "SELECT count(*) FROM exams"},
		{&in.ExamTerms, "SELECT count(*) FROM exam_terms"},
		{&in.Notices, "SELECT count(*) FROM notices"},
		{&in.Attendance, "SELECT count(*) FROM student_attendance"},
		{&in.Fees, "SELECT count(*) FROM student_fees"},
		{&in.Diaries, "SELECT count(*) FROM class_diaries"},
		{&in.Rooms, "SELECT count(*) FROM exam_rooms WHERE is_active"},
		{&in.ShowcaseRows, "SELECT count(*) FROM demo_records WHERE ref LIKE 'show/%'"},
		{&in.Admins, "SELECT count(*) FROM users WHERE role = 'admin' AND is_active"},
	}
	for _, c := range counts {
		if err := tx.Raw(c.query).Row().Scan(c.into); err != nil {
			return in, err
		}
	}
	if err := tx.Raw("SELECT coalesce(name_en, '') FROM school_settings WHERE id = 1").Row().Scan(&in.School); err != nil {
		return in, err
	}
	// The active session's name, when there is one.
	_ = tx.Raw("SELECT name FROM academic_sessions WHERE is_active ORDER BY start_date DESC LIMIT 1").Row().Scan(&in.Session)
	return in, nil
}
