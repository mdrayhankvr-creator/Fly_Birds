package showcase

import (
	"fmt"
	"strings"
)

// schoolPlan is the school as it stands once the academic step has added
// whatever was missing: the identifiers every later step works with.
type schoolPlan struct {
	session string
	// classes are the school's classes, ordered by grade.
	classes []*planClass
	byGrade map[int]*planClass

	subjects  map[string]string // subject code → id
	groups    map[string]string // group code → id
	rooms     map[string]string // room name → id
	employees map[string]string // staff code → employee id
	users     map[string]string // staff code → user id
	// teacherOf maps a lesson owner (section id for an ordinary lesson,
	// class id for a combined one) and a subject id to the employee who
	// teaches it: "owner|subject".
	teacherOf map[string]string
	students  []student
}

// planClass is one class of the school.
type planClass struct {
	id, name   string
	grade      int
	usesGroups bool
	sections   []*planSection
	subjects   []*planSubject
}

// planSection is one section of a class. Classes 9 and 10 keep one section
// per stream, which is how the school already runs them, so a stream's
// subjects are ordinary lessons of its own section.
type planSection struct {
	id, name, code, letter string
	group                  string // group code, empty when the class has no streams
	class                  *planClass
	room                   string // the classroom its ordinary lessons use
}

// planSubject is one subject of one class, with how often it is taught.
type planSubject struct {
	id, code       string
	nameEN, nameBN string
	required       bool
	fourth         bool
	religion       bool
	// groups are the streams that take it; empty means the whole class.
	groups []string
	// periods a week, per section.
	periods int
	class   *planClass
}

// combined is true when the subject is taught to a roster drawn from the
// class rather than to a whole section: the religion options and the fourth
// subjects.
func (s *planSubject) combined() bool { return s.religion || s.fourth }

// takenBy is whether a section's students take this subject at all, by the
// stream restriction alone. Religion and fourth-subject rosters are decided
// per student, not per section.
func (s *planSubject) takenBy(sec *planSection) bool {
	if len(s.groups) == 0 {
		return true
	}
	for _, g := range s.groups {
		if g == sec.group {
			return true
		}
	}
	return false
}

func (c *planClass) subject(code string) *planSubject {
	for _, s := range c.subjects {
		if s.code == code {
			return s
		}
	}
	return nil
}

func (c *planClass) section(letter string) *planSection {
	for _, s := range c.sections {
		if s.letter == letter {
			return s
		}
	}
	return nil
}

// ordinary are the subjects taught to whole sections.
func (c *planClass) ordinary() []*planSubject {
	out := []*planSubject{}
	for _, s := range c.subjects {
		if s.periods > 0 && !s.combined() {
			out = append(out, s)
		}
	}
	return out
}

// cohorts are the subjects taught to a roster drawn from the whole class.
func (c *planClass) cohorts() []*planSubject {
	out := []*planSubject{}
	for _, s := range c.subjects {
		if s.periods > 0 && s.combined() {
			out = append(out, s)
		}
	}
	return out
}

func (p *schoolPlan) class(grade int) *planClass { return p.byGrade[grade] }

func (p *schoolPlan) sectionID(grade int, letter string) string {
	c := p.byGrade[grade]
	if c == nil {
		return ""
	}
	if s := c.section(letter); s != nil {
		return s.id
	}
	return ""
}

// sections are every section of the school, ordered by class then section.
func (p *schoolPlan) sections() []*planSection {
	out := []*planSection{}
	for _, c := range p.classes {
		out = append(out, c.sections...)
	}
	return out
}

// student is one pupil of the showcase school.
type student struct {
	id       string
	ref      string
	admitNo  string
	nameEN   string
	nameBN   string
	grade    int
	section  string // section letter
	roll     int
	gender   string
	religion string // subject code, 111 or 112
	group    string // group code, classes 9 and 10 only
	fourth   string // fourth subject code, when the class has options
	userID   string
}

// gradeWords recognise the grade an existing class name stands for, whether
// the school wrote "Class Six", "SIX-06" or "6".
var gradeWords = []struct {
	grade int
	words []string
}{
	{10, []string{"TEN", "10"}},
	{9, []string{"NINE", "09", "9"}},
	{8, []string{"EIGHT", "08", "8"}},
	{7, []string{"SEVEN", "07", "7"}},
	{6, []string{"SIX", "06", "6"}},
}

// gradeOfName is the grade a class name stands for, or 0.
func gradeOfName(name string) int {
	up := strings.ToUpper(name)
	for _, g := range gradeWords {
		if strings.Contains(up, g.words[0]) {
			return g.grade
		}
	}
	for _, g := range gradeWords {
		for _, w := range g.words[1:] {
			if strings.Contains(up, w) {
				return g.grade
			}
		}
	}
	return 0
}

// sectionLetter is the letter an existing section goes by: "A" from "A",
// "Section A", "SIX-A" or "NINE-A-SCIENCE".
func sectionLetter(name, code string) string {
	clean := strings.ToUpper(strings.TrimSpace(name))
	clean = strings.TrimPrefix(clean, "SECTION ")
	if len(clean) == 1 && clean[0] >= 'A' && clean[0] <= 'Z' {
		return clean
	}
	for _, part := range strings.FieldsFunc(strings.ToUpper(code), func(r rune) bool {
		return r == '-' || r == '_' || r == ' ' || r == '/'
	}) {
		if len(part) == 1 && part[0] >= 'A' && part[0] <= 'Z' {
			return part
		}
	}
	if len(clean) > 0 && clean[0] >= 'A' && clean[0] <= 'Z' {
		return clean[:1]
	}
	return ""
}

// groupOfSection is the stream an existing section holds, read from its code
// and name ("NINE-B-COMMERCE" is the business section).
func groupOfSection(name, code string) string {
	up := strings.ToUpper(code + " " + name)
	for _, g := range groupSpecs {
		for _, w := range g.keywords {
			if strings.Contains(up, w) {
				return g.code
			}
		}
	}
	return ""
}

// assignGroups gives every section of a streamed class a stream: the one its
// name says, else the one whose section letter it carries, else the first
// stream still unclaimed. A class may run two sections of one stream.
func assignGroups(sections []*planSection) {
	claimed := map[string]bool{}
	for _, sec := range sections {
		if g := groupOfSection(sec.name, sec.code); g != "" {
			sec.group = g
			claimed[g] = true
		}
	}
	for _, sec := range sections {
		if sec.group != "" {
			continue
		}
		for _, g := range groupSpecs {
			if g.section == sec.letter && !claimed[g.code] {
				sec.group = g.code
				claimed[g.code] = true
				break
			}
		}
	}
	for _, sec := range sections {
		if sec.group != "" {
			continue
		}
		for _, g := range groupSpecs {
			if !claimed[g.code] {
				sec.group = g.code
				claimed[g.code] = true
				break
			}
		}
		if sec.group == "" {
			sec.group = groupSpecs[0].code
		}
	}
}

// assignRooms gives every section its own classroom and keeps the halls and
// laboratories for the combined lessons.
func (p *schoolPlan) assignRooms() error {
	taken := map[string]bool{}
	for _, name := range fourthRooms {
		taken[name] = true
	}
	for _, name := range religionRooms {
		taken[name] = true
	}
	free := []string{}
	for _, spec := range roomSpecs {
		if spec.kind == "classroom" && !taken[spec.name] {
			free = append(free, spec.name)
		}
	}
	sections := p.sections()
	if len(sections) > len(free) {
		return fmt.Errorf("%d sections need %d classrooms; the showcase plan registers %d", len(sections), len(sections), len(free))
	}
	for i, sec := range sections {
		sec.room = free[i]
	}
	return nil
}
