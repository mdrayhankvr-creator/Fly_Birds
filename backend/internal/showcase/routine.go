package showcase

import (
	"fmt"
	"sort"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/routine"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/staff"
)

// routine builds and publishes the class routine with the professional class
// planner: the plan is previewed first (the preview refuses teacher, section
// and room clashes, lessons outside a teaching period, rooms that are not
// registered, a combined roster beyond a room's capacity and any subject
// whose weekly count does not match its frequency), saved as a draft bound
// to that preview's digest, and only then published.
func (r *run) routine() error {
	p := r.plan
	alloc, err := r.allocation()
	if err != nil {
		return err
	}
	cohorts, req, err := timetable(p, alloc)
	if err != nil {
		return err
	}
	solved, err := solve(req)
	if err != nil {
		return err
	}
	if clashes := conflicts(req, solved); len(clashes) > 0 {
		return fmt.Errorf("the timetable has %d clashes, the first being: %s", len(clashes), clashes[0])
	}
	if err := r.assignments(alloc); err != nil {
		return err
	}

	plan := routine.ClassPlan{SessionID: p.session}
	plan.Config = routine.ClassPlanConfig{
		StartTime: dayStart, EndTime: dayEnd, LunchStart: breakStart, LunchMinutes: breakMinutes,
		PeriodMinutes: periodMinutes, TransitionMinutes: 0, Days: teachingDayNumbers,
		AvailabilityConfirmed: true,
	}
	sections := map[string]*planSection{}
	for _, cl := range p.classes {
		for _, sec := range cl.sections {
			sections[sec.id] = sec
		}
		for _, sub := range cl.subjects {
			plan.Config.Frequencies = append(plan.Config.Frequencies, routine.TeachingFrequency{
				ClassID: cl.id, SubjectID: sub.id, PeriodsPerWeek: sub.periods,
			})
		}
	}

	skipped := map[string]bool{}
	for _, c := range cohorts {
		members := r.roster(c.class, c.subject)
		if len(members) == 0 {
			// Nobody in the class chose it, so there is no lesson to hold.
			// The subject's frequency does not apply to a section whose
			// pupils do not take it, so the plan stays consistent.
			skipped[c.class.name+" "+c.subject.nameEN] = true
			continue
		}
		employee := p.employees[c.teacher]
		if employee == "" {
			return fmt.Errorf("%s is not on the staff", c.teacher)
		}
		day, period := c.slot/periodsPerDay, c.slot%periodsPerDay
		start, end := periodTimes(period)
		plan.CombinedSlots = append(plan.CombinedSlots, routine.CombinedInput{
			ClassID: c.class.id, SubjectID: c.subject.id, TeacherID: employee,
			DayOfWeek: teachingDayNumbers[day], StartTime: start, EndTime: end,
			Room: c.room, StudentIDs: members,
		})
	}
	for _, l := range solved.lessons {
		sec := sections[l.section]
		if sec == nil {
			return fmt.Errorf("the solver placed a lesson in unknown section %q", l.section)
		}
		day, period := l.slot/periodsPerDay, l.slot%periodsPerDay
		start, end := periodTimes(period)
		plan.Slots = append(plan.Slots, routine.ClassInput{
			SessionID: p.session, ClassID: sec.class.id, SectionID: sec.id,
			SubjectID: l.subject, TeacherID: p.employees[l.teacher],
			DayOfWeek: teachingDayNumbers[day], StartTime: start, EndTime: end, Room: sec.room,
		})
	}
	for what := range skipped {
		r.note("no pupil chose %s, so it has no combined lesson", what)
	}
	r.report.Routine = RoutineReport{
		Lessons: len(plan.Slots), Cohorts: len(plan.CombinedSlots), BusiestLoad: busiestDay(req, solved),
	}

	preview, err := r.svc.planner.Preview(r.ctx, plan)
	if err != nil {
		return fmt.Errorf("preview the routine: %w", err)
	}
	r.report.Routine.Issues = len(preview.Issues)
	r.report.Routine.Version = preview.PublishedVersion
	if len(preview.Issues) > 0 {
		return fmt.Errorf("the class planner refused the routine: %d issues, the first being %s (%s)",
			len(preview.Issues), preview.Issues[0].Code, preview.Issues[0].Message)
	}
	if samePlan(preview.Existing, plan.Slots) && len(preview.ExistingCombined) == len(plan.CombinedSlots) {
		r.note("the published routine already matches this plan; it was left as it is")
		return nil
	}
	draft, err := r.svc.planner.SaveDraft(r.ctx, r.admin, plan, preview.Digest)
	if err != nil {
		return fmt.Errorf("save the routine draft: %w", err)
	}
	if _, err := r.ensure("routine_plan", ref("routine", SessionName), func() (string, error) {
		return draft.ID, nil
	}); err != nil {
		return err
	}
	fresh, err := r.svc.planner.Preview(r.ctx, plan)
	if err != nil {
		return err
	}
	published, err := r.svc.planner.Publish(r.ctx, r.admin, p.session, draft.ID, fresh.Digest, true)
	if err != nil {
		return fmt.Errorf("publish the routine: %w", err)
	}
	r.report.Routine.Version = published.Version
	r.report.Created["routine_lesson"] += len(plan.Slots)
	r.report.Created["routine_combined_lesson"] += len(plan.CombinedSlots)
	return nil
}

// assignments records who teaches which class subject, which the planner
// requires before it will place a lesson, and which the staff screens show.
func (r *run) assignments(alloc *allocation) error {
	p := r.plan
	type duty struct{ employee, class, subject string }
	want := map[duty]bool{}
	add := func(staffCode, classID, subjectID string) {
		if employee := p.employees[staffCode]; employee != "" {
			want[duty{employee, classID, subjectID}] = true
		}
	}
	for _, cl := range p.classes {
		for _, sub := range cl.subjects {
			if who := alloc.teacherOfCohort(sub); who != "" {
				add(who, cl.id, sub.id)
			}
			for _, sec := range cl.sections {
				if who := alloc.teacherOfSection(sec, sub); who != "" {
					add(who, cl.id, sub.id)
				}
			}
		}
	}
	duties := []duty{}
	for d := range want {
		duties = append(duties, d)
	}
	sort.Slice(duties, func(i, j int) bool {
		a, b := duties[i], duties[j]
		if a.employee != b.employee {
			return a.employee < b.employee
		}
		if a.class != b.class {
			return a.class < b.class
		}
		return a.subject < b.subject
	})
	for _, d := range duties {
		var exists int64
		if err := r.tx.Raw(`SELECT count(*) FROM teacher_assignments
WHERE employee_id = ? AND session_id = ? AND class_id = ? AND subject_id = ?`,
			d.employee, p.session, d.class, d.subject).Row().Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		if _, err := r.svc.staff.AddAssignment(r.ctx, r.admin, d.employee, staff.AssignmentInput{
			SessionID: p.session, ClassID: d.class, SubjectID: d.subject,
		}); err != nil {
			return fmt.Errorf("record a teaching assignment: %w", err)
		}
		r.report.Created["teacher_assignment"]++
	}
	return nil
}

// roster is the identifiers of the pupils who attend a combined lesson, in a
// stable order: the pupils of that class who chose that subject.
func (r *run) roster(cl *planClass, sub *planSubject) []string {
	ids := []string{}
	for _, st := range r.plan.students {
		if st.grade != cl.grade {
			continue
		}
		switch {
		case sub.religion && st.religion == sub.code:
			ids = append(ids, st.id)
		case sub.fourth && st.fourth == sub.code:
			ids = append(ids, st.id)
		}
	}
	sort.Strings(ids)
	return ids
}

// samePlan reports whether the published lessons already are the proposed
// ones, so a repeat run republishes nothing.
func samePlan(existing, proposed []routine.ClassInput) bool {
	if len(existing) != len(proposed) || len(proposed) == 0 {
		return false
	}
	key := func(v routine.ClassInput) string {
		return fmt.Sprintf("%s|%s|%s|%d|%s|%s|%s", v.SectionID, v.SubjectID, v.TeacherID, v.DayOfWeek, v.StartTime, v.EndTime, v.Room)
	}
	have := map[string]int{}
	for _, v := range existing {
		have[key(v)]++
	}
	for _, v := range proposed {
		have[key(v)]--
	}
	for _, n := range have {
		if n != 0 {
			return false
		}
	}
	return true
}
