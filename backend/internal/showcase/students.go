package showcase

import (
	"errors"
	"fmt"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/blueprints"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/people"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/users"
)

// guardianRef is a guardian a sibling can be attached to.
type guardianRef struct{ id, phone, name string }

// enrolled is a pupil the school already has on a section's roll.
type enrolled struct {
	ID, AdmissionNo, NameEN, NameBN, DateOfBirth, Status, Gender, UserID string
	RollNo                                                               *int
}

// students brings every section up to strength. Pupils the school already
// has are kept exactly as they are and counted; the rest of the seats are
// filled with fictional pupils, each with a guardian and a login. A few
// pairs are siblings, sharing one guardian and the phone their logins sign
// in with, so the one-phone-two-children case is visible on the screens.
// Every login's one-time password goes to the encrypted credentials file
// only.
func (r *run) students() error {
	p := r.plan
	index := 0
	family := []guardianRef{}
	for _, cl := range p.classes {
		for _, sec := range cl.sections {
			rows := []enrolled{}
			if err := r.tx.Raw(`SELECT s.id::text AS id, s.admission_no, s.name_en, s.name_bn,
coalesce(s.date_of_birth::text,'') AS date_of_birth, s.status, coalesce(s.gender,'') AS gender,
coalesce(s.user_id::text,'') AS user_id, s.roll_no
FROM students s JOIN student_enrolments en ON en.student_id = s.id
WHERE en.session_id = ? AND en.section_id = ? AND en.state = 'current' AND en.student_status = 'active'
ORDER BY s.roll_no NULLS LAST, s.admission_no`, p.session, sec.id).Scan(&rows).Error; err != nil {
				return err
			}
			highest := 0
			for _, row := range rows {
				index++
				st := student{
					id: row.ID, admitNo: row.AdmissionNo, nameEN: row.NameEN, nameBN: row.NameBN,
					grade: cl.grade, section: sec.letter, gender: row.Gender, userID: row.UserID,
					religion: religionOf(index),
				}
				if row.RollNo != nil {
					st.roll = *row.RollNo
					if *row.RollNo > highest {
						highest = *row.RollNo
					}
				}
				if cl.usesGroups {
					st.group = sec.group
					st.fourth = fourthFor(cl, sec, index)
				}
				if err := r.senior(st, cl, row); err != nil {
					return err
				}
				p.students = append(p.students, st)
			}
			want := studentsPerSection
			if r.opt.StudentsPerSection > 0 {
				want = r.opt.StudentsPerSection
			}
			for seat := len(rows); seat < want; seat++ {
				index++
				highest++
				st, err := r.admit(cl, sec, index, highest, &family)
				if err != nil {
					return err
				}
				p.students = append(p.students, st)
			}
		}
	}
	return nil
}

// admit creates one fictional pupil with a guardian and a login.
func (r *run) admit(cl *planClass, sec *planSection, index, roll int, family *[]guardianRef) (student, error) {
	p := r.plan
	admission := fmt.Sprintf("SHOW-%d%s-%02d", cl.grade, sec.letter, roll)
	reference := ref("student", admission)
	nameEN, nameBN, gender, religion := pupilName(index)
	st := student{
		ref: reference, admitNo: admission, nameEN: nameEN, nameBN: nameBN,
		grade: cl.grade, section: sec.letter, roll: roll, gender: gender, religion: religion,
	}
	if cl.usesGroups {
		st.group = sec.group
		st.fourth = fourthFor(cl, sec, index)
	}
	// Every eleventh pupil joins an existing family, so some guardians have
	// two children on one phone.
	sibling := index%11 == 6 && len(*family) > 0
	var parent guardianRef
	if sibling {
		parent = (*family)[(index/11)%len(*family)]
	}
	id, err := r.ensure("student", reference, func() (string, error) {
		rollNo := roll
		in := people.AdmissionInput{
			IdempotencyKey: stableUUID(reference),
			Student: people.StudentInput{
				AdmissionNo: admission, NameEN: nameEN, NameBN: nameBN,
				DateOfBirth: fmt.Sprintf("%d-%02d-%02d", 2026-cl.grade-6, 1+index%12, 1+index%27),
				Status:      "active", SessionID: p.session, ClassID: cl.id,
				SectionID: sec.id, RollNo: &rollNo,
				Gender: strptr(gender),
			},
			Account: people.AdmissionAccount{Create: true},
		}
		if sibling {
			in.Guardians = []people.AdmissionGuardian{{
				GuardianID: parent.id, Relationship: "Guardian", IsPrimary: true,
			}}
		} else {
			gEN, gBN, relationship := guardianName(index, nameEN, nameBN, religion)
			in.Guardians = []people.AdmissionGuardian{{
				New: &people.GuardianInput{
					NameEN: gEN, NameBN: gBN, Phone: pupilPhone(index),
					Address: "Jalalabad, Sylhet",
				},
				Relationship: relationship, IsPrimary: true, ConfirmNew: true,
			}}
		}
		out, err := r.svc.people.Admit(r.ctx, people.Actor{ID: r.admin, Role: "admin"}, in)
		if err != nil {
			return "", err
		}
		if out.Login != nil && out.Login.InitialPassword != "" {
			expires := r.today
			if out.Login.PasswordExpiresAt != nil {
				expires = *out.Login.PasswordExpiresAt
			}
			r.credential(Credential{
				Kind: "student", Name: nameEN, Role: "student", LoginID: out.Login.LoginID,
				Email: out.Login.Email, Password: out.Login.InitialPassword, ExpiresAt: expires,
				Class: cl.name, Section: sec.name,
			})
		}
		if len(out.Guardians) > 0 && !sibling {
			*family = append(*family, guardianRef{
				id: out.Guardians[0].GuardianID, phone: out.Guardians[0].Phone, name: out.Guardians[0].GuardianName,
			})
		}
		return out.Student.ID, nil
	})
	if err != nil {
		return st, err
	}
	st.id = id
	if err := r.scan(&st.userID, "SELECT coalesce(user_id::text, '') FROM students WHERE id = ?", id); err != nil {
		return st, err
	}
	// The login signs in with the guardian's number; siblings share it.
	phone := pupilPhone(index)
	if sibling {
		phone = parent.phone
	}
	if st.userID != "" {
		var stored string
		if err := r.scan(&stored, "SELECT coalesce(login_phone, '') FROM users WHERE id = ?", st.userID); err != nil {
			return st, err
		}
		if stored == "" {
			if _, err := r.svc.users.SetLoginPhone(r.ctx, r.admin, st.userID, users.PhoneInput{LoginPhone: phone}); err != nil {
				return st, fmt.Errorf("login phone for %s: %w", admission, err)
			}
			r.report.Created["login_phone"]++
		}
	}
	if cl.usesGroups {
		if err := r.senior(st, cl, enrolled{
			ID: st.id, AdmissionNo: admission, NameEN: nameEN, NameBN: nameBN, Status: "active",
			Gender: gender, UserID: st.userID, RollNo: &roll,
			DateOfBirth: fmt.Sprintf("%d-%02d-%02d", 2026-cl.grade-6, 1+index%12, 1+index%27),
		}); err != nil {
			return st, err
		}
	}
	return st, nil
}

// fourthFor is the fourth subject a senior pupil takes: one of the options
// their stream allows, spread across the stream's pupils.
func fourthFor(cl *planClass, sec *planSection, index int) string {
	options := []string{}
	for _, sub := range cl.subjects {
		if sub.fourth && sub.periods > 0 && sub.takenBy(sec) {
			options = append(options, sub.code)
		}
	}
	if len(options) == 0 {
		return ""
	}
	return options[index%len(options)]
}

// senior records a class 9 or 10 pupil's stream and fourth subject, the same
// way the student profile screen saves them. The pupil's own record is
// written back exactly as it stands, so nothing else about them changes.
func (r *run) senior(st student, cl *planClass, row enrolled) error {
	p := r.plan
	if st.group == "" {
		return nil
	}
	var group, fourth string
	if err := r.scan(&group, `SELECT coalesce((SELECT group_id::text FROM student_group_choices
WHERE student_id = ? AND session_id = ?), '')`, st.id, p.session); err != nil {
		return err
	}
	if err := r.scan(&fourth, `SELECT coalesce((SELECT subject_id::text FROM student_subject_choices
WHERE student_id = ? AND session_id = ? AND role = 'optional'), '')`, st.id, p.session); err != nil {
		return err
	}
	wantFourth := ""
	if st.fourth != "" {
		if sub := cl.subject(st.fourth); sub != nil {
			wantFourth = sub.id
		}
	}
	if group == p.groups[st.group] && (wantFourth == "" || fourth != "") {
		return nil
	}
	in := people.StudentInput{
		AdmissionNo: row.AdmissionNo, NameEN: row.NameEN, NameBN: row.NameBN,
		DateOfBirth: row.DateOfBirth, Status: row.Status,
		SessionID: p.session, ClassID: cl.id, SectionID: p.sectionID(cl.grade, st.section),
		RollNo: row.RollNo,
	}
	if row.UserID != "" {
		in.UserID = row.UserID
	}
	if row.Gender != "" {
		in.Gender = strptr(row.Gender)
	}
	if groupID := p.groups[st.group]; groupID != "" && group != groupID {
		in.GroupID = &groupID
	}
	if wantFourth != "" && fourth == "" {
		in.FourthSubjectID = &wantFourth
	}
	if in.GroupID == nil && in.FourthSubjectID == nil {
		return nil
	}
	// The stream has to be on record before the fourth subject can be
	// checked against it, so a pupil who has neither is saved twice.
	if in.GroupID != nil && in.FourthSubjectID != nil {
		fourthOnly := in.FourthSubjectID
		in.FourthSubjectID = nil
		if _, err := r.svc.people.SaveStudent(r.ctx, people.Actor{ID: r.admin, Role: "admin"}, st.id, in); err != nil {
			return fmt.Errorf("stream of %s: %w", st.admitNo, err)
		}
		r.report.Created["group_choice"]++
		in.GroupID = nil
		in.FourthSubjectID = fourthOnly
	}
	if _, err := r.svc.people.SaveStudent(r.ctx, people.Actor{ID: r.admin, Role: "admin"}, st.id, in); err != nil {
		return fmt.Errorf("stream and fourth subject of %s: %w", st.admitNo, err)
	}
	if in.GroupID != nil {
		r.report.Created["group_choice"]++
	}
	if in.FourthSubjectID != nil {
		r.report.Created["fourth_subject_choice"]++
	}
	return nil
}

// choices records each class's religion options and each pupil's religion
// choice, so the combined religion lessons have a roster and the results
// engine knows which paper every pupil sits. It also records the fourth
// subject of the junior classes, which have options but no streams.
func (r *run) choices() error {
	p := r.plan
	for _, cl := range p.classes {
		view, err := r.svc.blueprints.ReligionChoices(r.ctx, p.session, cl.id)
		if err != nil {
			return err
		}
		want := map[string]bool{}
		ids := []string{}
		for _, code := range religionSubjects {
			sub := cl.subject(code)
			if sub == nil {
				continue
			}
			want[sub.id] = true
			ids = append(ids, sub.id)
		}
		have := map[string]bool{}
		for _, o := range view.Options {
			have[o.ID] = true
		}
		if len(ids) > 0 && !sameSet(have, want) {
			if view, err = r.svc.blueprints.SaveReligionOptions(r.ctx, r.admin, p.session, cl.id, ids, view.Digest, true); err != nil {
				return fmt.Errorf("religion options for %s: %w", cl.name, err)
			}
			r.report.Created["religion_options"]++
		}
		choices := []blueprints.ReligionChoice{}
		for _, st := range p.students {
			if st.grade != cl.grade {
				continue
			}
			sub := cl.subject(st.religion)
			if sub == nil {
				continue
			}
			choices = append(choices, blueprints.ReligionChoice{StudentID: st.id, SubjectID: sub.id})
		}
		if len(choices) > 0 {
			// Already recorded choices are left alone; saving is only needed
			// while some pupil of the class still has none.
			var missing int64
			if err := r.tx.Raw(`SELECT count(*) FROM student_enrolments en
WHERE en.session_id = ? AND en.class_id = ? AND en.state = 'current' AND en.student_status = 'active'
AND NOT EXISTS (SELECT 1 FROM student_subject_choices ch
  WHERE ch.student_id = en.student_id AND ch.session_id = en.session_id AND ch.role = 'religion')`,
				p.session, cl.id).Row().Scan(&missing); err != nil {
				return err
			}
			if missing > 0 {
				if _, err := r.svc.blueprints.SaveReligionChoices(r.ctx, r.admin, p.session, cl.id, choices, view.Digest, true); err != nil {
					if errors.Is(err, blueprints.ErrInUse) {
						r.note("religion choices for %s were left as they are: results are already published", cl.name)
					} else {
						return fmt.Errorf("religion choices for %s: %w", cl.name, err)
					}
				} else {
					r.report.Created["religion_choice"] += len(choices)
				}
			}
		}
		if err := r.fourthChoices(cl); err != nil {
			return err
		}
	}
	return nil
}

// fourthChoices records the fourth subject of a class without streams,
// where the choice is the pupil's own and not the stream's.
func (r *run) fourthChoices(cl *planClass) error {
	if cl.usesGroups {
		return nil // recorded with the stream, on the pupil's own record
	}
	options := []*planSubject{}
	for _, sub := range cl.subjects {
		if sub.fourth && sub.periods > 0 {
			options = append(options, sub)
		}
	}
	if len(options) == 0 {
		return nil
	}
	choices := []blueprints.Choice{}
	for i, st := range r.plan.students {
		if st.grade != cl.grade {
			continue
		}
		choices = append(choices, blueprints.Choice{StudentID: st.id, SubjectID: options[i%len(options)].id})
	}
	if len(choices) == 0 {
		return nil
	}
	var missing int64
	if err := r.tx.Raw(`SELECT count(*) FROM student_enrolments en
WHERE en.session_id = ? AND en.class_id = ? AND en.state = 'current' AND en.student_status = 'active'
AND NOT EXISTS (SELECT 1 FROM student_subject_choices ch
  WHERE ch.student_id = en.student_id AND ch.session_id = en.session_id AND ch.role = 'optional')`,
		r.plan.session, cl.id).Row().Scan(&missing); err != nil {
		return err
	}
	if missing == 0 {
		return nil
	}
	if _, err := r.svc.blueprints.SaveChoices(r.ctx, r.admin, r.plan.session, cl.id, choices, true); err != nil {
		if errors.Is(err, blueprints.ErrInUse) {
			r.note("fourth subjects for %s were left as they are: results are already published", cl.name)
			return nil
		}
		return fmt.Errorf("fourth subjects for %s: %w", cl.name, err)
	}
	r.report.Created["fourth_subject_choice"] += len(choices)
	return nil
}

// fourthOf records which fourth subject each pupil of the plan ended up
// with, read back from the database, so the combined lesson rosters and the
// marks agree with what the school stores.
func (r *run) fourthOf() error {
	p := r.plan
	for i := range p.students {
		st := &p.students[i]
		cl := p.class(st.grade)
		if cl == nil {
			continue
		}
		var subjectID string
		if err := r.scan(&subjectID, `SELECT coalesce((SELECT subject_id::text FROM student_subject_choices
WHERE student_id = ? AND session_id = ? AND role = 'optional'), '')`, st.id, p.session); err != nil {
			return err
		}
		st.fourth = ""
		for _, sub := range cl.subjects {
			if sub.id == subjectID {
				st.fourth = sub.code
			}
		}
		var religionID string
		if err := r.scan(&religionID, `SELECT coalesce((SELECT subject_id::text FROM student_subject_choices
WHERE student_id = ? AND session_id = ? AND role = 'religion'), '')`, st.id, p.session); err != nil {
			return err
		}
		if religionID != "" {
			for _, sub := range cl.subjects {
				if sub.id == religionID {
					st.religion = sub.code
				}
			}
		} else {
			st.religion = ""
		}
	}
	return nil
}

func sameSet(a, b map[string]bool) bool {
	for k := range a {
		if !b[k] {
			return false
		}
	}
	for k := range b {
		if !a[k] {
			return false
		}
	}
	return true
}

func strptr(v string) *string { return &v }

// pupilPhone is a guardian's mobile number in the 0171 test range.
func pupilPhone(index int) string { return fmt.Sprintf("0171%07d", 1000+index) }
