package showcase

import (
	"fmt"
	"sort"
)

// The weekly plan is derived from the school's structure and the staff
// roster alone — no identifiers of its own, no writes — so it can be solved
// and checked by an ordinary test. The run then translates the result into
// the class planner's input.

// weeklyCap is the most periods one teacher may take in a week.
const weeklyCap = maxPerDay * teachingDays

// allocation is who teaches what: one teacher per section subject, and one
// per combined subject of a class.
type allocation struct {
	// ordinary maps "sectionID|subjectID" to a staff code.
	ordinary map[string]string
	// cohort maps "classID|subjectID" to a staff code.
	cohort map[string]string
	// load is how many periods a week each staff code teaches.
	load map[string]int
}

func (a *allocation) teacherOfSection(sec *planSection, sub *planSubject) string {
	return a.ordinary[sec.id+"|"+sub.id]
}

func (a *allocation) teacherOfCohort(sub *planSubject) string {
	return a.cohort[sub.class.id+"|"+sub.id]
}

// teachingJob is one teaching duty to give to a member of staff.
type teachingJob struct {
	class   *planClass
	section *planSection // nil for a combined lesson
	subject *planSubject
	periods int
}

// candidates are the staff qualified to teach a subject code.
func candidates(code string) []string {
	out := []string{}
	for _, spec := range staffSpecs {
		if spec.kind != "teacher" {
			continue
		}
		for _, c := range spec.subjects {
			if c == code {
				out = append(out, spec.code)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// jobs is every teaching duty the week holds, in a stable order.
func jobs(p *schoolPlan) []teachingJob {
	out := []teachingJob{}
	for _, cl := range p.classes {
		for _, sub := range cl.ordinary() {
			for _, sec := range cl.sections {
				if sub.takenBy(sec) {
					out = append(out, teachingJob{class: cl, section: sec, subject: sub, periods: sub.periods})
				}
			}
		}
		for _, sub := range cl.cohorts() {
			out = append(out, teachingJob{class: cl, subject: sub, periods: sub.periods})
		}
	}
	return out
}

// allocate spreads the teaching duties over the qualified staff, giving each
// duty to whoever is carrying the least so far. Scarce subjects are placed
// first, so a teacher who is the only one qualified is never crowded out.
func allocate(p *schoolPlan) (*allocation, error) {
	all := jobs(p)
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		na, nb := len(candidates(a.subject.code)), len(candidates(b.subject.code))
		if na != nb {
			return na < nb
		}
		if a.periods != b.periods {
			return a.periods > b.periods
		}
		if a.class.grade != b.class.grade {
			return a.class.grade < b.class.grade
		}
		if a.subject.code != b.subject.code {
			return a.subject.code < b.subject.code
		}
		ka, kb := "", ""
		if a.section != nil {
			ka = a.section.letter
		}
		if b.section != nil {
			kb = b.section.letter
		}
		return ka < kb
	})
	out := &allocation{ordinary: map[string]string{}, cohort: map[string]string{}, load: map[string]int{}}
	// Combined lessons that run side by side need different teachers, so a
	// teacher already taking one of a class's religion lessons is passed
	// over for the other, and likewise for its fourth subjects. The two
	// kinds sit at different periods, so one teacher may take both.
	cohortTaken := map[string]bool{} // "classID|kind|staff"
	kindOf := func(sub *planSubject) string {
		if sub.religion {
			return "religion"
		}
		return "fourth"
	}
	for _, job := range all {
		pool := candidates(job.subject.code)
		if len(pool) == 0 {
			return nil, fmt.Errorf("no member of staff teaches %s (%s)", job.subject.code, job.subject.nameEN)
		}
		best, bestLoad := "", 0
		for _, who := range pool {
			if job.section == nil && cohortTaken[job.class.id+"|"+kindOf(job.subject)+"|"+who] {
				continue
			}
			if out.load[who]+job.periods > weeklyCap {
				continue
			}
			if best == "" || out.load[who] < bestLoad {
				best, bestLoad = who, out.load[who]
			}
		}
		if best == "" {
			return nil, fmt.Errorf("%s %s cannot be given to any of %v within %d periods a week",
				job.class.name, job.subject.nameEN, pool, weeklyCap)
		}
		out.load[best] += job.periods
		if job.section == nil {
			out.cohort[job.class.id+"|"+job.subject.id] = best
			cohortTaken[job.class.id+"|"+kindOf(job.subject)+"|"+best] = true
		} else {
			out.ordinary[job.section.id+"|"+job.subject.id] = best
		}
	}
	return out, nil
}

// cohortSpec is one combined lesson of the weekly plan, before its roster is
// resolved.
type cohortSpec struct {
	class   *planClass
	subject *planSubject
	// teacher is the staff code who takes it.
	teacher string
	slot    int
	room    string
}

// timetable lays out the week: the combined lessons at the periods each
// class keeps for them, and every section's remaining requirements.
func timetable(p *schoolPlan, alloc *allocation) ([]cohortSpec, scheduleRequest, error) {
	req := scheduleRequest{slots: weekSlots, periodsDay: periodsPerDay, maxPerDay: maxPerDay}
	cohorts := []cohortSpec{}
	for _, cl := range p.classes {
		religionAt, fourthAt := []int{}, []int{}
		for slot, kind := range combinedSlotsFor(cl.grade) {
			switch kind {
			case religionPeriod:
				religionAt = append(religionAt, slot)
			case fourthPeriod:
				fourthAt = append(fourthAt, slot)
			}
		}
		sort.Ints(religionAt)
		sort.Ints(fourthAt)

		religion, fourth := []*planSubject{}, []*planSubject{}
		for _, sub := range cl.cohorts() {
			if sub.religion {
				religion = append(religion, sub)
			} else {
				fourth = append(fourth, sub)
			}
		}
		if len(fourth) > len(fourthRooms) {
			return nil, req, fmt.Errorf("%s has %d fourth subjects; only %d rooms are kept for them", cl.name, len(fourth), len(fourthRooms))
		}
		place := func(subs []*planSubject, slots []int, rooms func(int) string) error {
			for _, sub := range subs {
				if sub.periods > len(slots) {
					return fmt.Errorf("%s %s wants %d combined periods; %s keeps %d",
						cl.name, sub.nameEN, sub.periods, cl.name, len(slots))
				}
				who := alloc.teacherOfCohort(sub)
				if who == "" {
					return fmt.Errorf("no teacher allocated for %s %s", cl.name, sub.nameEN)
				}
				for i := 0; i < sub.periods; i++ {
					cohorts = append(cohorts, cohortSpec{
						class: cl, subject: sub, teacher: who, slot: slots[i], room: rooms(indexOf(subs, sub)),
					})
				}
			}
			return nil
		}
		if err := place(religion, religionAt, func(i int) string {
			if room, ok := religionRooms[religion[i].code]; ok {
				return room
			}
			return fourthRooms[i%len(fourthRooms)]
		}); err != nil {
			return nil, req, err
		}
		if err := place(fourth, fourthAt, func(i int) string { return fourthRooms[i%len(fourthRooms)] }); err != nil {
			return nil, req, err
		}
		// Every section keeps the class's combined periods free and asks for
		// its own ordinary lessons.
		reserved := map[int]bool{}
		for _, slot := range religionAt {
			if len(religion) > 0 {
				reserved[slot] = true
			}
		}
		for _, slot := range fourthAt {
			if len(fourth) > 0 {
				reserved[slot] = true
			}
		}
		for _, sec := range cl.sections {
			s := scheduleSection{key: sec.id, reserved: map[int]bool{}}
			for slot := range reserved {
				s.reserved[slot] = true
			}
			for _, sub := range cl.ordinary() {
				if !sub.takenBy(sec) {
					continue
				}
				who := alloc.teacherOfSection(sec, sub)
				if who == "" {
					return nil, req, fmt.Errorf("no teacher allocated for %s %s %s", cl.name, sec.name, sub.nameEN)
				}
				s.demands = append(s.demands, demand{subject: sub.id, teacher: who, count: sub.periods})
			}
			want := len(reserved)
			for _, d := range s.demands {
				want += d.count
			}
			if want > weekSlots {
				return nil, req, fmt.Errorf("%s %s needs %d periods of the %d the week holds", cl.name, sec.name, want, weekSlots)
			}
			req.sections = append(req.sections, s)
		}
	}
	for _, c := range cohorts {
		sections := []string{}
		for _, sec := range c.class.sections {
			sections = append(sections, sec.id)
		}
		req.fixed = append(req.fixed, fixedLesson{subject: c.subject.id, teacher: c.teacher, slot: c.slot, sections: sections})
	}
	// Parallel combined lessons must not want one teacher or one room twice.
	seen := map[string]string{}
	for _, c := range cohorts {
		for _, key := range []string{fmt.Sprintf("t|%d|%s", c.slot, c.teacher), fmt.Sprintf("r|%d|%s", c.slot, c.room)} {
			if other, taken := seen[key]; taken {
				return nil, req, fmt.Errorf("combined lessons clash at slot %d: %s and %s (%s)", c.slot, other, c.subject.nameEN, key)
			}
			seen[key] = c.class.name + " " + c.subject.nameEN
		}
	}
	return cohorts, req, nil
}

func indexOf(subs []*planSubject, want *planSubject) int {
	for i, s := range subs {
		if s == want {
			return i
		}
	}
	return 0
}
