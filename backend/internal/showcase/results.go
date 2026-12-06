package showcase

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/blueprints"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/exams"
)

// halfYearly is the term whose results are published, and the classes whose
// marks are entered. Two classes are enough for the demonstration — one
// junior, one with groups and a fourth subject — and keep a run short.
const halfYearly = "Half Yearly Examination"

var markedGrades = []int{6, 9}

// sheetShape is how a subject's marks are divided. The creative question
// and multiple-choice split is the NCTB pattern; practical subjects carry a
// third component.
func sheetShape(code string) []blueprints.Component {
	pass := func(v float64) *float64 { return &v }
	spec, known := subjectSpecOf(code)
	switch {
	case known && spec.practical:
		return []blueprints.Component{
			{Key: "CQ", Full: 50, Pass: pass(17)},
			{Key: "MCQ", Full: 25, Pass: pass(9)},
			{Key: "PRAC", Full: 25, Pass: pass(9)},
		}
	case known && spec.single:
		return []blueprints.Component{{Key: "TOTAL", Full: 100}}
	default:
		return []blueprints.Component{
			{Key: "CQ", Full: 70, Pass: pass(23)},
			{Key: "MCQ", Full: 30, Pass: pass(10)},
		}
	}
}

// results creates the half yearly term, gives classes six and nine a
// blueprint whose sheets carry creative-question, multiple-choice and
// practical components, creates the term's exams, enters every mark, then
// takes the results through the review workflow: approved by the head
// teacher's office and published by the administrator, so transcripts, the
// tabulation sheet and the merit list all have a published version to print.
func (r *run) results() error {
	p := r.plan
	start := r.today.AddDate(0, 0, -45)
	termID, err := r.ensure("exam_term", ref("term", halfYearly), func() (string, error) {
		term, err := r.svc.blueprints.SaveTerm(r.ctx, r.admin, "", blueprints.TermInput{
			SessionID: p.session, Name: halfYearly, Kind: "term",
			StartsOn: start.Format(time.DateOnly), EndsOn: start.AddDate(0, 0, 9).Format(time.DateOnly),
		})
		return term.ID, err
	})
	if err != nil {
		return err
	}
	// The blueprint of each marked class, activated so the term can be set up.
	codeOf := map[string]string{}
	for code, id := range p.subjects {
		codeOf[id] = code
	}
	for _, grade := range markedGrades {
		cl := p.class(grade)
		if cl == nil {
			continue
		}
		classID := cl.id
		var active int64
		if err := r.tx.Raw(`SELECT count(*) FROM blueprint_versions v
JOIN assessment_blueprints b ON b.id = v.blueprint_id
WHERE b.session_id = ? AND b.class_id = ? AND v.status = 'active'`, p.session, classID).Row().Scan(&active); err != nil {
			return err
		}
		if active > 0 {
			continue
		}
		draft, err := r.svc.blueprints.CreateBlueprint(r.ctx, r.admin, p.session, classID, "")
		if err != nil {
			return fmt.Errorf("blueprint for class %d: %w", grade, err)
		}
		definition := draft.Definition
		for i := range definition.Subjects {
			code := codeOf[definition.Subjects[i].SubjectID]
			for j := range definition.Subjects[i].Sheets {
				definition.Subjects[i].Sheets[j].Components = sheetShape(code)
				definition.Subjects[i].Sheets[j].Pass = 33
			}
		}
		saved, err := r.svc.blueprints.SaveDraft(r.ctx, r.admin, draft.ID, definition)
		if err != nil {
			return fmt.Errorf("blueprint draft for class %d: %w", grade, err)
		}
		if len(saved.Issues) > 0 {
			return fmt.Errorf("blueprint for class %d was refused: %s", grade, saved.Issues[0].Message)
		}
		if _, err := r.svc.blueprints.Activate(r.ctx, r.admin, draft.ID); err != nil {
			return fmt.Errorf("activate the blueprint for class %d: %w", grade, err)
		}
		if _, err := r.ensure("blueprint", ref("blueprint", fmt.Sprint(grade)), func() (string, error) {
			return draft.ID, nil
		}); err != nil {
			return err
		}
	}
	// The term's exams: one per section per assessment, with a sheet for
	// every subject.
	classIDs := []string{}
	for _, grade := range markedGrades {
		if cl := p.class(grade); cl != nil {
			classIDs = append(classIDs, cl.id)
		}
	}
	plan, err := r.svc.blueprints.SetupPlan(r.ctx, termID)
	if err != nil {
		return err
	}
	due := map[string]string{}
	for _, a := range plan.Assessments {
		due[a.Key] = start.AddDate(0, 0, 14).Format(time.DateOnly)
	}
	if len(due) == 0 {
		due["EX1"] = start.AddDate(0, 0, 14).Format(time.DateOnly)
	}
	if _, err := r.svc.blueprints.SaveSetup(r.ctx, r.admin, termID, blueprints.Setup{ClassIDs: classIDs, Due: due}); err != nil {
		return fmt.Errorf("set up the term: %w", err)
	}
	created, err := r.svc.blueprints.CreateTerm(r.ctx, r.admin, termID)
	if err != nil && !errors.Is(err, blueprints.ErrSetupBlocked) {
		return fmt.Errorf("create the term's exams: %w", err)
	}
	if err == nil {
		r.report.Created["exam"] += created.ExamsCreated
		r.report.Created["exam_sheet"] += created.SheetsCreated
	}

	// Marks. Every sheet of every exam of the term is filled in.
	type sheetRow struct {
		ExamID, SectionID, SubjectID, SheetID, Status string
	}
	rows := []sheetRow{}
	if err := r.tx.Raw(`SELECT e.id AS exam_id, e.section_id, es.subject_id, es.id AS sheet_id, e.status
FROM exams e JOIN exam_subjects es ON es.exam_id = e.id
WHERE e.term_id = ? ORDER BY e.id, es.id`, termID).Scan(&rows).Error; err != nil {
		return err
	}
	components := map[string][]string{}
	componentRows := []struct{ ExamSubjectID, ComponentKey string }{}
	if err := r.tx.Raw(`SELECT c.exam_subject_id, c.component_key FROM exam_subject_components c
JOIN exam_subjects es ON es.id = c.exam_subject_id JOIN exams e ON e.id = es.exam_id
WHERE e.term_id = ? ORDER BY c.exam_subject_id, c.component_key`, termID).Scan(&componentRows).Error; err != nil {
		return err
	}
	for _, row := range componentRows {
		components[row.ExamSubjectID] = append(components[row.ExamSubjectID], row.ComponentKey)
	}
	byStudent := map[string][]student{}
	for _, st := range p.students {
		byStudent[p.sectionID(st.grade, st.section)] = append(byStudent[p.sectionID(st.grade, st.section)], st)
	}
	takes, err := r.taken()
	if err != nil {
		return err
	}
	entries := map[string][]exams.MarkEntry{}
	for _, row := range rows {
		if row.Status != "draft" {
			continue // already published; marks are frozen
		}
		for _, st := range byStudent[row.SectionID] {
			if !takes[st.id+"|"+row.SubjectID] {
				continue
			}
			entry := exams.MarkEntry{ExamSubjectID: row.SheetID, StudentID: st.id, Status: exams.StatusPresent}
			keys := components[row.SheetID]
			if len(keys) <= 1 {
				total := markFor(st, row.SubjectID, "TOTAL", 100)
				entry.Marks = &total
			} else {
				entry.Components = map[string]float64{}
				for _, key := range keys {
					entry.Components[key] = markFor(st, row.SubjectID, key, componentFull(key, codeOf[row.SubjectID]))
				}
			}
			// One pupil in each marked class was away for a paper.
			if st.roll == 13 && codeOf[row.SubjectID] == "154" {
				entry = exams.MarkEntry{ExamSubjectID: row.SheetID, StudentID: st.id, Status: exams.StatusAbsent}
			}
			entries[row.ExamID] = append(entries[row.ExamID], entry)
		}
	}
	examIDs := make([]string, 0, len(entries))
	for id := range entries {
		examIDs = append(examIDs, id)
	}
	sort.Strings(examIDs)
	for _, examID := range examIDs {
		var entered int64
		if err := r.tx.Raw(`SELECT count(*) FROM exam_marks WHERE exam_id = ?`, examID).Row().Scan(&entered); err != nil {
			return err
		}
		if entered > 0 {
			continue
		}
		result, err := r.svc.exams.SaveMarkEntries(r.ctx, r.admin, "admin", examID, entries[examID])
		if err != nil {
			return fmt.Errorf("enter marks: %w", err)
		}
		if len(result.Errors) > 0 {
			return fmt.Errorf("marks were refused: %s for student %s", result.Errors[0].Code, result.Errors[0].StudentID)
		}
		r.report.Created["exam_mark"] += len(result.Saved)
	}
	// Publish every exam of the term, which grades every sheet.
	published := []string{}
	if err := r.tx.Raw("SELECT id::text FROM exams WHERE term_id = ? ORDER BY id", termID).Scan(&published).Error; err != nil {
		return err
	}
	for _, examID := range published {
		var status string
		if err := r.scan(&status, "SELECT status FROM exams WHERE id = ?", examID); err != nil {
			return err
		}
		if status != "draft" {
			continue
		}
		if _, err := r.svc.exams.SetState(r.ctx, r.admin, examID, "published"); err != nil {
			return fmt.Errorf("publish an exam of the term: %w", err)
		}
		r.report.Created["exam_published"]++
	}
	// The term result of each marked class: reviewed, approved, published.
	for _, grade := range markedGrades {
		cl := p.class(grade)
		if cl == nil {
			continue
		}
		if err := r.publishTerm(termID, cl.id, grade); err != nil {
			return err
		}
	}
	return nil
}

// publishTerm takes one class's term results through review, approval and
// publication, which is what gives the transcripts, tabulation sheet and
// merit list a version to print.
func (r *run) publishTerm(termID, classID string, grade int) error {
	scope := exams.ScopeRef{Scope: exams.ScopeTerm, ScopeID: termID, ClassID: classID}
	view, err := r.svc.results.Review(r.ctx, scope)
	if err != nil {
		return fmt.Errorf("review class %d: %w", grade, err)
	}
	if view.Published != nil && view.Changed == 0 {
		return nil // already published and nothing has changed since
	}
	if len(view.Blockers) > 0 {
		return fmt.Errorf("class %d results are blocked: %s", grade, view.Blockers[0].Code)
	}
	if view.Approval == nil {
		if view, err = r.svc.results.Approve(r.ctx, r.admin, exams.ApproveInput{
			ScopeRef: scope, InputsSHA256: view.InputsSHA256,
			Reason: "Checked against the mark sheets of every section.",
		}); err != nil {
			return fmt.Errorf("approve class %d: %w", grade, err)
		}
		r.report.Created["result_approval"]++
	}
	if view.Approval == nil {
		return fmt.Errorf("class %d results were approved but no approval is pending", grade)
	}
	// The publication identifier is the pending approval's own: publishing
	// is the second pair of eyes agreeing to exactly what was approved.
	if _, err := r.svc.results.Publish(r.ctx, r.admin, exams.PublishInput{
		ScopeRef: scope, PublicationID: view.Approval.ID,
	}); err != nil {
		if errors.Is(err, exams.ErrAlreadyPublished) {
			return nil
		}
		return fmt.Errorf("publish class %d: %w", grade, err)
	}
	r.report.Created["result_publication"]++
	return nil
}

// taken is every subject each pupil of the session sits: everyone sits the
// required ones, while a group subject or a fourth subject belongs to those
// who chose it. The database function the planner and the results engine
// both use answers this, so the showcase cannot disagree with them; asking
// once for the whole session saves thousands of round trips.
func (r *run) taken() (map[string]bool, error) {
	rows := []struct{ StudentID, SubjectID string }{}
	if err := r.tx.Raw(`SELECT en.student_id::text AS student_id, acs.subject_id::text AS subject_id
FROM student_enrolments en
JOIN academic_class_subjects acs ON acs.class_id = en.class_id
JOIN academic_subjects s ON s.id = acs.subject_id AND s.is_active
WHERE en.session_id = ? AND en.state = 'current' AND en.student_status = 'active'
AND student_takes_subject(en.student_id, en.session_id, en.class_id, acs.subject_id)`, r.plan.session).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		out[row.StudentID+"|"+row.SubjectID] = true
	}
	return out, nil
}

func componentFull(key, code string) float64 {
	for _, c := range sheetShape(code) {
		if c.Key == key {
			return c.Full
		}
	}
	return 100
}

// markFor is a repeatable, plausible mark: most pupils do well, a few sit
// near the pass mark and a couple fail a paper.
func markFor(st student, subjectID, component string, full float64) float64 {
	seed := hashKey(st.id+subjectID+component) % 100
	share := 0.0
	switch {
	case seed < 8:
		share = 0.30 + float64(seed)/100 // a failed paper
	case seed < 25:
		share = 0.42 + float64(seed%7)/50
	case seed < 70:
		share = 0.58 + float64(seed%11)/50
	default:
		share = 0.78 + float64(seed%9)/60
	}
	if share > 0.98 {
		share = 0.98
	}
	marks := float64(int(full*share*2+0.5)) / 2 // halves, as mark sheets use
	if marks > full {
		marks = full
	}
	return marks
}
