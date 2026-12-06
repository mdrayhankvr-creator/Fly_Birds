package showcase

import (
	"fmt"
	"sort"
)

// The weekly timetable is solved here, away from the database, so the result
// can be checked by an ordinary test: every lesson a section needs is placed
// exactly once, no teacher, section or room is in two places at once, and no
// teacher takes more than maxPerDay periods on a day.
//
// The combined (cohort) lessons are placed first, at the slots each class
// keeps for them, because they fix both a teacher and whole sections. The
// ordinary section lessons are then fitted around them, most-loaded teacher
// first, each lesson taking the free period that leaves the teacher's and the
// section's days most evenly filled.

// demand is one subject a section must be taught, and by whom.
type demand struct {
	subject string
	teacher string
	count   int
}

// scheduleSection is one section's requirements.
type scheduleSection struct {
	key      string
	demands  []demand
	reserved map[int]bool // slots kept for the class's combined lessons
}

// fixedLesson is a combined lesson already placed: it occupies its teacher
// and every section whose pupils attend it.
type fixedLesson struct {
	subject  string
	teacher  string
	slot     int
	sections []string
}

type scheduleRequest struct {
	slots      int
	periodsDay int
	maxPerDay  int
	sections   []scheduleSection
	fixed      []fixedLesson
}

// placed is one scheduled ordinary lesson.
type placed struct {
	section string
	subject string
	teacher string
	slot    int
}

type scheduleResult struct {
	lessons []placed
}

// solve places every ordinary lesson. It tries a few deterministic orderings
// and returns the first complete, conflict-free timetable, so the same inputs
// always produce the same routine.
func solve(req scheduleRequest) (scheduleResult, error) {
	var last error
	for attempt := 0; attempt < 24; attempt++ {
		out, err := solveOnce(req, attempt)
		if err == nil {
			return out, nil
		}
		last = err
	}
	return scheduleResult{}, fmt.Errorf("no conflict-free timetable was found: %w", last)
}

func solveOnce(req scheduleRequest, attempt int) (scheduleResult, error) {
	type unit struct {
		section  string
		subject  string
		teacher  string
		load     int
		sequence int
	}
	load := map[string]int{}
	for _, s := range req.sections {
		for _, d := range s.demands {
			load[d.teacher] += d.count
		}
	}
	for _, f := range req.fixed {
		load[f.teacher]++
	}
	units := []unit{}
	for _, s := range req.sections {
		for _, d := range s.demands {
			for i := 0; i < d.count; i++ {
				units = append(units, unit{section: s.key, subject: d.subject, teacher: d.teacher, load: load[d.teacher], sequence: i})
			}
		}
	}
	// Most-loaded teachers first; the attempt number rotates the order of
	// equally loaded work so a different arrangement is tried on a retry.
	sort.SliceStable(units, func(i, j int) bool {
		a, b := units[i], units[j]
		if a.load != b.load {
			return a.load > b.load
		}
		ra := (hashKey(a.teacher+"|"+a.section) + attempt*7) % 1021
		rb := (hashKey(b.teacher+"|"+b.section) + attempt*7) % 1021
		if ra != rb {
			return ra < rb
		}
		if a.section != b.section {
			return a.section < b.section
		}
		if a.subject != b.subject {
			return a.subject < b.subject
		}
		return a.sequence < b.sequence
	})

	reserved := map[string]map[int]bool{}
	for _, s := range req.sections {
		reserved[s.key] = s.reserved
	}
	teacherBusy := map[string]map[int]bool{}
	sectionBusy := map[string]map[int]bool{}
	teacherDay := map[string][]int{}
	sectionDay := map[string][]int{}
	subjectDay := map[string]map[int]int{} // section|subject → day → count
	days := req.slots / req.periodsDay
	busy := func(m map[string]map[int]bool, key string) map[int]bool {
		if m[key] == nil {
			m[key] = map[int]bool{}
		}
		return m[key]
	}
	perDay := func(m map[string][]int, key string) []int {
		if m[key] == nil {
			m[key] = make([]int, days)
		}
		return m[key]
	}
	// Parallel combined lessons share a period: each occupies its own
	// teacher, and together they occupy the sections they draw pupils from,
	// which is counted once however many of them run side by side.
	for _, f := range req.fixed {
		busy(teacherBusy, f.teacher)[f.slot] = true
		perDay(teacherDay, f.teacher)[f.slot/req.periodsDay]++
		for _, s := range f.sections {
			if busy(sectionBusy, s)[f.slot] {
				continue
			}
			busy(sectionBusy, s)[f.slot] = true
			perDay(sectionDay, s)[f.slot/req.periodsDay]++
		}
	}

	out := scheduleResult{}
	for _, u := range units {
		type option struct {
			slot             int
			tDay, sDay, same int
		}
		options := []option{}
		for slot := 0; slot < req.slots; slot++ {
			day := slot / req.periodsDay
			if reserved[u.section][slot] || sectionBusy[u.section][slot] || teacherBusy[u.teacher][slot] {
				continue
			}
			if perDay(teacherDay, u.teacher)[day] >= req.maxPerDay {
				continue
			}
			options = append(options, option{
				slot: slot,
				tDay: perDay(teacherDay, u.teacher)[day],
				sDay: perDay(sectionDay, u.section)[day],
				same: subjectDay[u.section+"|"+u.subject][day],
			})
		}
		if len(options) == 0 {
			return scheduleResult{}, fmt.Errorf("%s %s has no free period", u.section, u.subject)
		}
		// Prefer a day where the subject is not taught yet, then the
		// teacher's and the section's emptiest day.
		sort.SliceStable(options, func(i, j int) bool {
			a, b := options[i], options[j]
			if a.same != b.same {
				return a.same < b.same
			}
			if a.tDay != b.tDay {
				return a.tDay < b.tDay
			}
			if a.sDay != b.sDay {
				return a.sDay < b.sDay
			}
			// Rotate the starting period so sections do not all stack
			// their lessons into the first periods of the week.
			ra := (a.slot + attempt + hashKey(u.section)) % req.slots
			rb := (b.slot + attempt + hashKey(u.section)) % req.slots
			return ra < rb
		})
		choice := options[0].slot
		day := choice / req.periodsDay
		busy(teacherBusy, u.teacher)[choice] = true
		busy(sectionBusy, u.section)[choice] = true
		perDay(teacherDay, u.teacher)[day]++
		perDay(sectionDay, u.section)[day]++
		key := u.section + "|" + u.subject
		if subjectDay[key] == nil {
			subjectDay[key] = map[int]int{}
		}
		subjectDay[key][day]++
		out.lessons = append(out.lessons, placed{section: u.section, subject: u.subject, teacher: u.teacher, slot: choice})
	}
	sort.Slice(out.lessons, func(i, j int) bool {
		a, b := out.lessons[i], out.lessons[j]
		if a.slot != b.slot {
			return a.slot < b.slot
		}
		return a.section < b.section
	})
	return out, nil
}

// busiestDay is the most periods any teacher takes on one day, counting the
// combined lessons too.
func busiestDay(req scheduleRequest, res scheduleResult) int {
	days := req.slots / req.periodsDay
	count := map[string][]int{}
	add := func(teacher string, slot int) {
		if count[teacher] == nil {
			count[teacher] = make([]int, days)
		}
		count[teacher][slot/req.periodsDay]++
	}
	for _, f := range req.fixed {
		add(f.teacher, f.slot)
	}
	for _, l := range res.lessons {
		add(l.teacher, l.slot)
	}
	worst := 0
	for _, perDay := range count {
		for _, n := range perDay {
			if n > worst {
				worst = n
			}
		}
	}
	return worst
}

// conflicts lists every clash in a solved timetable: a teacher or a section
// in two places at once, a lesson in a slot a class keeps for its combined
// lessons, or a teacher over the daily limit. A correct timetable has none.
func conflicts(req scheduleRequest, res scheduleResult) []string {
	out := []string{}
	days := req.slots / req.periodsDay
	teacher := map[string]string{}
	section := map[string]string{}
	teacherDay := map[string][]int{}
	reserved := map[string]map[int]bool{}
	for _, s := range req.sections {
		reserved[s.key] = s.reserved
	}
	note := func(what string) { out = append(out, what) }
	occupy := func(subject, who string, slot int, index map[string]string, kind string) {
		key := fmt.Sprintf("%s|%d", who, slot)
		if prior, taken := index[key]; taken {
			note(fmt.Sprintf("%s %s is in two places in slot %d (%s and %s)", kind, who, slot, prior, subject))
			return
		}
		index[key] = subject
	}
	// A combined lesson takes its teacher and holds the sections it draws
	// pupils from; several may run side by side in one period, so the
	// sections are only marked as taken, never counted as a clash.
	for _, f := range req.fixed {
		occupy(f.subject, f.teacher, f.slot, teacher, "teacher")
		for _, s := range f.sections {
			section[fmt.Sprintf("%s|%d", s, f.slot)] = "combined lessons"
		}
		if teacherDay[f.teacher] == nil {
			teacherDay[f.teacher] = make([]int, days)
		}
		teacherDay[f.teacher][f.slot/req.periodsDay]++
	}
	for _, l := range res.lessons {
		occupy(l.subject, l.teacher, l.slot, teacher, "teacher")
		occupy(l.subject, l.section, l.slot, section, "section")
		if reserved[l.section][l.slot] {
			note(fmt.Sprintf("%s %s uses slot %d, which is kept for combined lessons", l.section, l.subject, l.slot))
		}
		if teacherDay[l.teacher] == nil {
			teacherDay[l.teacher] = make([]int, days)
		}
		teacherDay[l.teacher][l.slot/req.periodsDay]++
	}
	names := make([]string, 0, len(teacherDay))
	for name := range teacherDay {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for day, n := range teacherDay[name] {
			if n > req.maxPerDay {
				note(fmt.Sprintf("teacher %s takes %d periods on day %d", name, n, day))
			}
		}
	}
	return out
}

func hashKey(s string) int {
	h := 0
	for i := 0; i < len(s); i++ {
		h = h*31 + int(s[i])
		h %= 1 << 20
	}
	if h < 0 {
		h = -h
	}
	return h
}
