package showcase

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/auth"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/classteacher"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/staff"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/users"
)

// staffEmail is the login address of one member of staff. The domain is
// reserved for documentation and testing, so no mail can leave the school.
func staffEmail(code string) string {
	return strings.ToLower(strings.ReplaceAll(code, "show-", "")) + "@" + Domain
}

// staff creates the head teacher, the assistant head teacher, the subject
// teachers and the accountant, each with a login whose one-time password is
// returned once and written only to the encrypted credentials file. It then
// gives every section a class teacher who actually teaches it.
func (r *run) staff() error {
	for _, spec := range staffSpecs {
		if err := r.member(spec); err != nil {
			return fmt.Errorf("%s: %w", spec.code, err)
		}
	}
	return r.classTeachers()
}

// classTeachers gives every section a class teacher, chosen among the
// teachers who take that section's own lessons and spread so that nobody
// looks after two sections while a colleague looks after none.
func (r *run) classTeachers() error {
	p := r.plan
	alloc, err := r.allocation()
	if err != nil {
		return err
	}
	assigned, err := r.svc.classTeach.Sections(r.ctx, p.session)
	if err != nil {
		return err
	}
	already := map[string]bool{}
	duties := map[string]int{}
	for _, s := range assigned {
		if s.EmployeeID != nil && *s.EmployeeID != "" {
			already[s.SectionID] = true
			duties[*s.EmployeeID]++
		}
	}
	for _, sec := range p.sections() {
		if already[sec.id] {
			continue
		}
		// How many of this section's periods each teacher takes.
		periods := map[string]int{}
		for _, sub := range sec.class.ordinary() {
			if !sub.takenBy(sec) {
				continue
			}
			if who := alloc.teacherOfSection(sec, sub); who != "" {
				periods[who] += sub.periods
			}
		}
		candidates := []string{}
		for who := range periods {
			if spec, ok := staffSpecOf(who); ok && spec.role == "head_teacher" {
				continue
			}
			candidates = append(candidates, who)
		}
		sort.Slice(candidates, func(i, j int) bool {
			a, b := candidates[i], candidates[j]
			ea, eb := p.employees[a], p.employees[b]
			if duties[ea] != duties[eb] {
				return duties[ea] < duties[eb]
			}
			if periods[a] != periods[b] {
				return periods[a] > periods[b]
			}
			return a < b
		})
		if len(candidates) == 0 {
			r.note("%s %s has no teacher of its own yet, so it has no class teacher", sec.class.name, sec.name)
			continue
		}
		employee := p.employees[candidates[0]]
		if employee == "" {
			continue
		}
		if _, err := r.svc.classTeach.Assign(r.ctx, classteacher.Actor{ID: r.admin, Role: "admin"}, sec.id, employee); err != nil {
			return fmt.Errorf("class teacher of %s %s: %w", sec.class.name, sec.name, err)
		}
		duties[employee]++
		r.report.Created["class_teacher"]++
	}
	return nil
}

// allocation spreads the teaching duties over the staff. It depends on
// nothing but the plan, so it is worked out once and reused.
func (r *run) allocation() (*allocation, error) {
	if r.alloc != nil {
		return r.alloc, nil
	}
	alloc, err := allocate(r.plan)
	if err != nil {
		return nil, err
	}
	r.alloc = alloc
	return alloc, nil
}

func staffSpecOf(code string) (staffSpec, bool) {
	for _, spec := range staffSpecs {
		if spec.code == code {
			return spec, true
		}
	}
	return staffSpec{}, false
}

// member creates one member of staff and their login. Photographs are left
// empty: the school uploads its own.
func (r *run) member(spec staffSpec) error {
	p := r.plan
	email := staffEmail(spec.code)
	reference := ref("employee", spec.code)
	// A member of staff the school already has under this code is reused.
	var own, ownUser string
	if err := r.scan(&own, "SELECT id::text FROM employees WHERE upper(employee_code) = ?", spec.code); err != nil && !noRows(err) {
		return err
	}
	if own != "" {
		p.employees[spec.code] = own
		_ = r.scan(&ownUser, "SELECT coalesce(user_id::text, '') FROM employees WHERE id = ?", own)
		p.users[spec.code] = ownUser
		return nil
	}
	if spec.role == "accountant" {
		return r.accountant(spec, email, reference)
	}
	id, err := r.ensure("employee", reference, func() (string, error) {
		created, err := r.svc.staff.CreateWithLogin(r.ctx, r.admin, staff.CreateWithLoginInput{
			EmployeeCode:        spec.code,
			ConfirmEmployeeCode: spec.code,
			Role:                roleOf(spec),
			Email:               email,
			NameEN:              spec.en,
			NameBN:              spec.bn,
			Designation:         spec.designation,
			JoinedOn:            spec.joined,
			Qualifications:      spec.quals,
		}, "", nil)
		if err != nil {
			return "", err
		}
		r.credential(Credential{
			Kind: "staff", Name: spec.en, Role: created.Role, LoginID: created.Email, Email: created.Email,
			Password: created.InitialPassword, ExpiresAt: created.ExpiresAt, Note: spec.designation,
		})
		return created.Employee.ID, nil
	})
	if err != nil {
		return err
	}
	p.employees[spec.code] = id
	var user string
	if err := r.scan(&user, "SELECT coalesce(user_id::text, '') FROM employees WHERE id = ?", id); err != nil {
		return err
	}
	p.users[spec.code] = user
	return nil
}

// accountant creates the accounts clerk. The staff creation workflow issues
// teaching logins only, so the account is created and then given a one-time
// password by the ordinary administrator reset, which also makes the holder
// choose their own password at the first sign-in.
func (r *run) accountant(spec staffSpec, email, reference string) error {
	userID, err := r.ensure("user", ref("user", spec.code), func() (string, error) {
		opening, err := auth.TemporaryPassword() // never stored or shown
		if err != nil {
			return "", err
		}
		account, err := r.svc.users.Create(r.ctx, r.admin, users.CreateInput{
			Email: email, DisplayName: spec.en, Role: "accountant", Password: opening,
		})
		if err != nil {
			return "", err
		}
		reset, err := r.svc.users.ResetPassword(r.ctx, r.admin, account.ID)
		if err != nil {
			return "", err
		}
		r.credential(Credential{
			Kind: "staff", Name: spec.en, Role: "accountant", LoginID: email, Email: email,
			Password: reset.TemporaryPassword, ExpiresAt: reset.PasswordExpiresAt, Note: spec.designation,
		})
		return account.ID, nil
	})
	if err != nil {
		return err
	}
	r.plan.users[spec.code] = userID
	id, err := r.ensure("employee", reference, func() (string, error) {
		yes := true
		out, err := r.svc.staff.SaveEmployee(r.ctx, r.admin, "", staff.EmployeeInput{
			EmployeeCode: spec.code, UserID: &userID, Kind: spec.kind, NameEN: spec.en, NameBN: spec.bn,
			Designation: spec.designation, JoinedOn: spec.joined, IsActive: &yes,
		})
		return out.ID, err
	})
	if err != nil {
		return err
	}
	r.plan.employees[spec.code] = id
	return nil
}

func roleOf(spec staffSpec) string {
	if spec.role == "head_teacher" {
		return "head_teacher"
	}
	return "teacher"
}

// credential keeps a one-time password for the encrypted credentials file.
// It is never written to the report's text, the log or the audit trail.
func (r *run) credential(c Credential) {
	r.report.Credentials = append(r.report.Credentials, c)
}
