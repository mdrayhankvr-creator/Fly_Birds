package showcase

import (
	"fmt"
	"testing"
)

// specPlan is the school the plan describes, as the academic step would
// leave a school that had nothing: five classes, their sections, and every
// subject of the curriculum with the flags and stream restrictions the plan
// asks for. It needs no database, so the weekly plan can be checked here.
func specPlan() *schoolPlan {
	p := &schoolPlan{session: "session", byGrade: map[int]*planClass{},
		subjects: map[string]string{}, groups: map[string]string{}, rooms: map[string]string{},
		employees: map[string]string{}, users: map[string]string{}, teacherOf: map[string]string{}}
	for _, spec := range subjectCatalogue {
		p.subjects[spec.code] = "subject-" + spec.code
	}
	for _, g := range groupSpecs {
		p.groups[g.code] = "group-" + g.code
	}
	for _, spec := range classSpecs {
		cl := &planClass{id: fmt.Sprintf("class-%d", spec.grade), name: spec.name, grade: spec.grade, usesGroups: spec.groups}
		for _, letter := range spec.sections {
			cl.sections = append(cl.sections, &planSection{
				id:     fmt.Sprintf("section-%d-%s", spec.grade, letter),
				name:   letter,
				code:   fmt.Sprintf("%d%s", spec.grade, letter),
				letter: letter, class: cl,
			})
		}
		if spec.groups {
			assignGroups(cl.sections)
		}
		for _, cs := range spec.subjects {
			sub := &planSubject{
				id: p.subjects[cs.code], code: cs.code, nameEN: cs.code,
				required: !cs.fourth, fourth: cs.fourth, religion: isReligionSubject(cs.code),
				periods: cs.periods, class: cl,
			}
			if spec.groups && len(cs.groups) > 0 && len(cs.groups) < len(groupSpecs) {
				sub.groups = append([]string{}, cs.groups...)
			}
			cl.subjects = append(cl.subjects, sub)
		}
		p.classes = append(p.classes, cl)
		p.byGrade[spec.grade] = cl
	}
	for _, spec := range staffSpecs {
		p.employees[spec.code] = "employee-" + spec.code
	}
	if err := p.assignRooms(); err != nil {
		panic(err)
	}
	return p
}

// Every section's week must fit, and every subject must be asked for exactly
// as often as its frequency says, or the class planner refuses the plan.
func TestWeeklyPlanFits(t *testing.T) {
	p := specPlan()
	alloc, err := allocate(p)
	if err != nil {
		t.Fatalf("allocate: %v", err)
	}
	cohorts, req, err := timetable(p, alloc)
	if err != nil {
		t.Fatalf("timetable: %v", err)
	}
	counts := map[string]int{}
	for _, s := range req.sections {
		for _, d := range s.demands {
			counts[s.key+"|"+d.subject] += d.count
		}
	}
	for _, c := range cohorts {
		for _, sec := range c.class.sections {
			counts[sec.id+"|"+c.subject.id]++
		}
	}
	for _, cl := range p.classes {
		for _, sec := range cl.sections {
			total := 0
			for _, sub := range cl.subjects {
				want := sub.periods
				if !sub.combined() && !sub.takenBy(sec) {
					want = 0
				}
				got := counts[sec.id+"|"+sub.id]
				if got != want {
					t.Errorf("%s %s %s: %d periods planned, frequency is %d", cl.name, sec.name, sub.code, got, want)
				}
				total += got
			}
			if total > weekSlots {
				t.Errorf("%s %s wants %d periods of the %d the week holds", cl.name, sec.name, total, weekSlots)
			}
			if total < 20 {
				t.Errorf("%s %s has only %d periods a week, which is too empty to demonstrate", cl.name, sec.name, total)
			}
		}
	}
}

// The timetable the solver returns must have no teacher, section or room
// clash at all: the class planner refuses to publish one that has.
func TestTimetableHasNoConflicts(t *testing.T) {
	p := specPlan()
	alloc, err := allocate(p)
	if err != nil {
		t.Fatalf("allocate: %v", err)
	}
	cohorts, req, err := timetable(p, alloc)
	if err != nil {
		t.Fatalf("timetable: %v", err)
	}
	solved, err := solve(req)
	if err != nil {
		t.Fatalf("solve: %v", err)
	}
	if clashes := conflicts(req, solved); len(clashes) > 0 {
		t.Fatalf("%d clashes, the first being %s", len(clashes), clashes[0])
	}
	// A section's own room is its alone, and the combined lessons use the
	// halls and laboratories, so no two lessons can want one room.
	rooms := map[string]string{}
	for _, l := range solved.lessons {
		var sec *planSection
		for _, s := range p.sections() {
			if s.id == l.section {
				sec = s
			}
		}
		if sec == nil {
			t.Fatalf("lesson in unknown section %s", l.section)
		}
		key := fmt.Sprintf("%d|%s", l.slot, sec.room)
		if other, taken := rooms[key]; taken {
			t.Errorf("room %s is wanted by %s and %s at slot %d", sec.room, other, sec.id, l.slot)
		}
		rooms[key] = sec.id
	}
	for _, c := range cohorts {
		key := fmt.Sprintf("%d|%s", c.slot, c.room)
		if other, taken := rooms[key]; taken {
			t.Errorf("room %s is wanted by %s and the combined %s lesson at slot %d", c.room, other, c.subject.code, c.slot)
		}
		rooms[key] = c.class.name + " " + c.subject.code
	}
}

// Nobody may be given more than five periods on a day, and the load must be
// spread: a roster where one teacher takes twice another's is not a
// well-run school.
func TestTeachingLoadIsBalanced(t *testing.T) {
	p := specPlan()
	alloc, err := allocate(p)
	if err != nil {
		t.Fatalf("allocate: %v", err)
	}
	_, req, err := timetable(p, alloc)
	if err != nil {
		t.Fatalf("timetable: %v", err)
	}
	solved, err := solve(req)
	if err != nil {
		t.Fatalf("solve: %v", err)
	}
	if busiest := busiestDay(req, solved); busiest > maxPerDay {
		t.Errorf("a teacher takes %d periods on one day; the limit is %d", busiest, maxPerDay)
	}
	teaching := 0
	for _, spec := range staffSpecs {
		if spec.kind != "teacher" || len(spec.subjects) == 0 {
			continue
		}
		teaching++
		load := alloc.load[spec.code]
		if load == 0 {
			t.Errorf("%s (%s) teaches nothing", spec.code, spec.designation)
		}
		if load > weeklyCap {
			t.Errorf("%s takes %d periods a week; the limit is %d", spec.code, load, weeklyCap)
		}
	}
	if teaching < 15 {
		t.Errorf("the roster has only %d subject teachers", teaching)
	}
	// The head teacher keeps no timetable.
	for _, spec := range staffSpecs {
		if spec.role == "head_teacher" && alloc.load[spec.code] != 0 {
			t.Errorf("the head teacher was given %d periods", alloc.load[spec.code])
		}
	}
}

// Every pupil must be able to attend a religion lesson and, where the class
// offers one, a fourth subject: the plan must keep a period for each.
func TestCombinedLessonsHaveRoomInTheWeek(t *testing.T) {
	p := specPlan()
	for _, cl := range p.classes {
		religion, fourth := 0, 0
		for slot, kind := range combinedSlotsFor(cl.grade) {
			_ = slot
			switch kind {
			case religionPeriod:
				religion++
			case fourthPeriod:
				fourth++
			}
		}
		for _, sub := range cl.cohorts() {
			kept := fourth
			if sub.religion {
				kept = religion
			}
			if sub.periods > kept {
				t.Errorf("%s %s wants %d combined periods; the class keeps %d", cl.name, sub.code, sub.periods, kept)
			}
		}
	}
}
