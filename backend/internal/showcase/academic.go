package showcase

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/academic"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/academicsessions"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/routine"
)

// academic reads the academic year the school already keeps and adds only
// what is missing: the session, any class or section it has not got, the
// subjects of the national curriculum it has not got, the stream subject
// lists of classes 9 and 10, the rooms the routine needs, and the
// Sunday-to-Thursday week.
//
// Nothing the school already has is renamed, re-coded or removed. A class it
// runs as three stream sections stays three stream sections.
func (r *run) academic() error {
	p := &schoolPlan{
		byGrade: map[int]*planClass{}, subjects: map[string]string{}, groups: map[string]string{},
		rooms: map[string]string{}, employees: map[string]string{}, users: map[string]string{},
		teacherOf: map[string]string{},
	}
	r.plan = p

	if err := r.session(p); err != nil {
		return err
	}
	if err := r.leftovers(); err != nil {
		return err
	}
	// Friday and Saturday off, so the routine runs Sunday to Thursday.
	if err := r.weeklyOff(); err != nil {
		return err
	}
	if err := r.subjects(p); err != nil {
		return err
	}
	if err := r.groups(p); err != nil {
		return err
	}
	for _, spec := range classSpecs {
		if err := r.class(p, spec); err != nil {
			return fmt.Errorf("class %d: %w", spec.grade, err)
		}
	}
	sort.Slice(p.classes, func(i, j int) bool { return p.classes[i].grade < p.classes[j].grade })
	if err := r.rooms(p); err != nil {
		return err
	}
	if err := p.assignRooms(); err != nil {
		return err
	}
	return r.modules()
}

// leftovers reports people left behind by earlier testing. They are not
// touched: a demonstration reads better once they are gone, and the clean
// slate command is what removes them.
func (r *run) leftovers() error {
	var pupils, employees int64
	if err := r.tx.Raw("SELECT count(*) FROM students WHERE name_en ILIKE 'TEST%' OR name_en ILIKE '%(TEST)%'").Row().Scan(&pupils); err != nil {
		return err
	}
	if err := r.tx.Raw(`SELECT count(*) FROM employees WHERE synthetic_test
OR name_en ILIKE 'TEST%' OR name_en ILIKE '%(TEST)%'`).Row().Scan(&employees); err != nil {
		return err
	}
	if pupils+employees > 0 {
		r.note("the school still holds %d pupils and %d staff left over from testing, with TEST in their names; "+
			"they are left exactly as they are, but a demonstration reads better if clean-slate is run first and this command after it",
			pupils, employees)
	}
	return nil
}

// session reuses the session of this name, making it active, and creates it
// only when the school has none. A session the school named itself is never
// renamed.
func (r *run) session(p *schoolPlan) error {
	var existing string
	if err := r.scan(&existing, "SELECT id::text FROM academic_sessions WHERE name = ?", SessionName); err != nil && !noRows(err) {
		return err
	}
	if existing != "" {
		p.session = existing
	} else {
		id, err := r.ensure("session", ref("session", SessionName), func() (string, error) {
			s, err := r.svc.sessions.Create(r.ctx, r.admin, academicsessions.Input{
				Name:      SessionName,
				StartDate: SessionName + "-01-01",
				EndDate:   SessionName + "-12-31",
			})
			return s.ID, err
		})
		if err != nil {
			return err
		}
		p.session = id
	}
	var active bool
	if err := r.scan(&active, "SELECT is_active FROM academic_sessions WHERE id = ?", p.session); err != nil {
		return err
	}
	if !active {
		if _, err := r.svc.sessions.SetActive(r.ctx, r.admin, p.session, true); err != nil {
			return fmt.Errorf("make session %s active: %w", SessionName, err)
		}
	}
	return nil
}

// subjects matches every subject of the curriculum against the school's own
// by NCTB code and then by name, and creates only the ones it has not got.
// A subject stored under a bare placeholder name ("RELIGION") is given its
// proper name, because a demonstration reads it on every screen.
func (r *run) subjects(p *schoolPlan) error {
	type subjectRow struct{ ID, NameEN, NameBN, Code string }
	for _, spec := range subjectCatalogue {
		found := []subjectRow{}
		if err := r.tx.Raw(`SELECT id::text AS id, name_en, name_bn, btrim(code) AS code FROM academic_subjects
WHERE btrim(code) = ? OR lower(btrim(name_en)) = lower(?) ORDER BY (btrim(code) = ?) DESC LIMIT 1`,
			spec.code, spec.en, spec.code).Scan(&found).Error; err != nil {
			return err
		}
		var id, nameEN, code string
		if len(found) == 1 {
			id, nameEN, code = found[0].ID, found[0].NameEN, found[0].Code
		}
		if id == "" {
			created, err := r.ensure("subject", ref("subject", spec.code), func() (string, error) {
				yes := true
				s, err := r.svc.academic.SaveSubject(r.ctx, r.admin, "", academic.SubjectInput{
					NameEN: spec.en, NameBN: spec.bn, Code: spec.code, IsActive: &yes,
				})
				return s.ID, err
			})
			if err != nil {
				return fmt.Errorf("subject %s: %w", spec.code, err)
			}
			p.subjects[spec.code] = created
			continue
		}
		p.subjects[spec.code] = id
		// A placeholder name is replaced; a name the school chose is kept.
		if spec.placeholderEN != "" && strings.EqualFold(strings.TrimSpace(nameEN), spec.placeholderEN) {
			yes := true
			if _, err := r.svc.academic.SaveSubject(r.ctx, r.admin, id, academic.SubjectInput{
				NameEN: spec.en, NameBN: spec.bn, Code: code, IsActive: &yes,
			}); err != nil {
				return fmt.Errorf("name subject %s: %w", spec.code, err)
			}
			r.note("subject %s was stored as %q and is now %q", code, nameEN, spec.en)
			r.report.Created["subject_named"]++
		}
	}
	return nil
}

// groups matches the three streams by name and creates only the missing
// ones.
func (r *run) groups(p *schoolPlan) error {
	for i, g := range groupSpecs {
		var id string
		if err := r.scan(&id, "SELECT id::text FROM academic_groups WHERE lower(btrim(name_en)) = lower(?) LIMIT 1", g.en); err != nil && !noRows(err) {
			return err
		}
		if id == "" {
			for _, alias := range g.keywords {
				if err := r.scan(&id, "SELECT id::text FROM academic_groups WHERE upper(btrim(name_en)) LIKE ? LIMIT 1", alias+"%"); err != nil && !noRows(err) {
					return err
				}
				if id != "" {
					break
				}
			}
		}
		if id == "" {
			created, err := r.ensure("group", ref("group", g.code), func() (string, error) {
				yes := true
				out, err := r.svc.academic.SaveGroup(r.ctx, r.admin, "", academic.GroupInput{
					NameEN: g.en, NameBN: g.bn, DisplayOrder: (i + 1) * 10, IsActive: &yes,
				})
				return out.ID, err
			})
			if err != nil {
				return fmt.Errorf("group %s: %w", g.code, err)
			}
			id = created
		}
		p.groups[g.code] = id
	}
	return nil
}

// class resolves one class, its sections and its subjects.
func (r *run) class(p *schoolPlan, spec classSpec) error {
	cl := &planClass{grade: spec.grade, usesGroups: spec.groups}
	// The school's own class for this grade, whatever it calls it.
	rows := []struct{ ID, Name string }{}
	if err := r.tx.Raw("SELECT id::text AS id, name FROM academic_classes WHERE is_active ORDER BY display_order, name").Scan(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if gradeOfName(row.Name) == spec.grade {
			cl.id, cl.name = row.ID, row.Name
			break
		}
	}
	if cl.id == "" {
		id, err := r.ensure("class", ref("class", spec.name), func() (string, error) {
			yes, groups := true, spec.groups
			c, err := r.svc.academic.SaveClass(r.ctx, r.admin, "", academic.ClassInput{
				Name: spec.name, DisplayOrder: spec.order, IsActive: &yes, UsesGroups: &groups,
			})
			return c.ID, err
		})
		if err != nil {
			return err
		}
		cl.id, cl.name = id, spec.name
	} else {
		var uses bool
		if err := r.scan(&uses, "SELECT uses_groups FROM academic_classes WHERE id = ?", cl.id); err != nil {
			return err
		}
		cl.usesGroups = uses
		if spec.groups && !uses {
			r.note("%s does not use groups; its stream subjects are taught to the whole class", cl.name)
		}
	}
	p.classes = append(p.classes, cl)
	p.byGrade[spec.grade] = cl

	if err := r.sections(p, cl, spec); err != nil {
		return err
	}
	if err := r.mappings(p, cl, spec); err != nil {
		return err
	}
	if cl.usesGroups {
		if err := r.groupSubjects(p, cl, spec); err != nil {
			return err
		}
	}
	return r.classSubjects(p, cl, spec)
}

// sections keeps every section the class already runs and creates the
// showcase sections only when it runs none.
func (r *run) sections(p *schoolPlan, cl *planClass, spec classSpec) error {
	rows := []struct{ ID, Name, Code string }{}
	if err := r.tx.Raw(`SELECT id::text AS id, name, coalesce(code,'') AS code FROM academic_sections
WHERE session_id = ? AND class_id = ? AND is_active ORDER BY display_order, name`, p.session, cl.id).Scan(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		for i, letter := range spec.sections {
			id, err := r.ensure("section", ref("section", fmt.Sprintf("%d/%s", spec.grade, letter)), func() (string, error) {
				yes := true
				s, err := r.svc.sections.Save(r.ctx, r.admin, "", academic.SectionInput{
					SessionID: p.session, ClassID: cl.id, Name: letter,
					Code: fmt.Sprintf("%d%s", spec.grade, letter), DisplayOrder: i, IsActive: &yes,
				})
				return s.ID, err
			})
			if err != nil {
				return err
			}
			cl.sections = append(cl.sections, &planSection{
				id: id, name: letter, code: fmt.Sprintf("%d%s", spec.grade, letter), letter: letter, class: cl,
			})
		}
	} else {
		for i, row := range rows {
			letter := sectionLetter(row.Name, row.Code)
			if letter == "" {
				letter = string(rune('A' + i))
			}
			cl.sections = append(cl.sections, &planSection{
				id: row.ID, name: row.Name, code: row.Code, letter: letter, class: cl,
			})
		}
	}
	if cl.usesGroups {
		assignGroups(cl.sections)
	}
	return nil
}

// mappings adds the class subject mappings the class has not got. Flags on a
// mapping the school already made are left exactly as they are.
func (r *run) mappings(p *schoolPlan, cl *planClass, spec classSpec) error {
	for _, cs := range spec.subjects {
		subjectID, ok := p.subjects[cs.code]
		if !ok {
			return fmt.Errorf("subject %s is missing", cs.code)
		}
		var mapped int64
		if err := r.tx.Raw("SELECT count(*) FROM academic_class_subjects WHERE class_id = ? AND subject_id = ?", cl.id, subjectID).Row().Scan(&mapped); err != nil {
			return err
		}
		if mapped > 0 {
			continue
		}
		required, fourth := !cs.fourth, cs.fourth
		if _, err := r.svc.academic.CreateMapping(r.ctx, r.admin, cl.id, academic.MappingInput{
			SubjectID: subjectID, IsRequired: &required, IsFourthSubject: &fourth,
		}); err != nil {
			return fmt.Errorf("map subject %s: %w", cs.code, err)
		}
		r.report.Created["class_subject"]++
	}
	return nil
}

// groupSubjects adds the stream subject lists: each stream takes the common
// core and its own subjects. A subject the school already placed in a stream
// stays there, so this only ever widens the lists.
func (r *run) groupSubjects(p *schoolPlan, cl *planClass, spec classSpec) error {
	for _, g := range groupSpecs {
		groupID := p.groups[g.code]
		want := map[string]bool{}
		for _, cs := range spec.subjects {
			if len(cs.groups) == 0 || contains(cs.groups, g.code) {
				want[p.subjects[cs.code]] = true
			}
		}
		have := []string{}
		if err := r.tx.Raw("SELECT subject_id::text FROM class_group_subjects WHERE class_id = ? AND group_id = ?", cl.id, groupID).Scan(&have).Error; err != nil {
			return err
		}
		missing := false
		for _, id := range have {
			if !want[id] {
				want[id] = true // keep what the school chose
			}
		}
		for id := range want {
			found := false
			for _, h := range have {
				if h == id {
					found = true
					break
				}
			}
			if !found {
				missing = true
			}
		}
		if !missing {
			continue
		}
		ids := []string{}
		for id := range want {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		if _, err := r.svc.academic.SaveGroupSubjects(r.ctx, r.admin, cl.id, groupID, academic.GroupSubjectsInput{SubjectIDs: ids}); err != nil {
			return fmt.Errorf("stream %s subjects: %w", g.code, err)
		}
		r.report.Created["group_subjects"]++
	}
	return nil
}

// classSubjects reads back everything the class now teaches, with the flags
// and the stream restrictions the database holds, and gives each subject its
// weekly period count. A subject the showcase plan does not know is kept at
// zero periods: it stays on the class, examinable, but out of the routine.
func (r *run) classSubjects(p *schoolPlan, cl *planClass, spec classSpec) error {
	rows := []struct {
		ID, Code, NameEN, NameBN string
		IsRequired, IsFourth     bool
	}{}
	if err := r.tx.Raw(`SELECT s.id::text AS id, btrim(s.code) AS code, s.name_en, s.name_bn,
acs.is_required, acs.is_fourth_subject AS is_fourth
FROM academic_class_subjects acs JOIN academic_subjects s ON s.id = acs.subject_id
WHERE acs.class_id = ? AND s.is_active ORDER BY s.code`, cl.id).Scan(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		sub := &planSubject{
			id: row.ID, code: row.Code, nameEN: row.NameEN, nameBN: row.NameBN,
			required: row.IsRequired, fourth: row.IsFourth, religion: isReligionSubject(row.Code), class: cl,
		}
		for _, cs := range spec.subjects {
			if cs.code == row.Code {
				sub.periods = cs.periods
			}
		}
		if cl.usesGroups {
			names := []string{}
			if err := r.tx.Raw(`SELECT g.name_en FROM class_group_subjects gs JOIN academic_groups g ON g.id = gs.group_id
WHERE gs.class_id = ? AND gs.subject_id = ?`, cl.id, row.ID).Scan(&names).Error; err != nil {
				return err
			}
			for _, name := range names {
				for _, g := range groupSpecs {
					if strings.EqualFold(strings.TrimSpace(name), g.en) || groupOfSection(name, name) == g.code {
						sub.groups = append(sub.groups, g.code)
					}
				}
			}
			sub.groups = dedupe(sub.groups)
			// A subject every stream takes is not a restriction at all.
			if len(sub.groups) == len(groupSpecs) {
				sub.groups = nil
			}
		}
		// A stream subject no section of this class holds cannot be
		// timetabled: it stays on the class, examinable, at no periods.
		if sub.periods > 0 && !sub.combined() && len(sub.groups) > 0 {
			taken := false
			for _, sec := range cl.sections {
				if sub.takenBy(sec) {
					taken = true
				}
			}
			if !taken {
				r.note("%s has no section for %s, so it is not timetabled", cl.name, sub.nameEN)
				sub.periods = 0
			}
		}
		cl.subjects = append(cl.subjects, sub)
	}
	return nil
}

// rooms registers the rooms the routine uses. A room the school already has
// under the same name is reused.
func (r *run) rooms(p *schoolPlan) error {
	for _, spec := range roomSpecs {
		var own string
		if err := r.scan(&own, "SELECT id::text FROM exam_rooms WHERE lower(name) = lower(?)", spec.name); err != nil && !noRows(err) {
			return err
		}
		if own != "" {
			p.rooms[spec.name] = own
			continue
		}
		id, err := r.ensure("room", ref("room", spec.name), func() (string, error) {
			yes, capacity := true, spec.capacity
			out, err := r.svc.terms.SaveRoom(r.ctx, r.admin, "", routine.RoomInput{
				Name: spec.name, NameBN: spec.bn, Kind: spec.kind, Capacity: &capacity, IsActive: &yes,
			})
			return out.ID, err
		})
		if err != nil {
			return err
		}
		p.rooms[spec.name] = id
	}
	return nil
}

// modules switches on every module the demonstration needs.
func (r *run) modules() error {
	for _, m := range []string{"academics", "students", "staff", "attendance", "routine", "examinations", "fees", "notices", "diary", "analytics"} {
		enabled, err := r.svc.school.Enabled(r.ctx, m)
		if err != nil {
			return err
		}
		if !enabled {
			if _, err := r.svc.school.SetModule(r.ctx, r.admin, m, true, true); err != nil {
				return fmt.Errorf("enable module %s: %w", m, err)
			}
			r.report.Created["module_enabled"]++
		}
	}
	return nil
}

// weeklyOff sets Friday and Saturday as the weekly off days, keeping every
// other school setting exactly as it is (the same round trip the settings
// screen makes).
func (r *run) weeklyOff() error {
	current, err := r.svc.school.Settings(r.ctx)
	if err != nil {
		return err
	}
	have := map[int]bool{}
	for _, d := range current.WeeklyOffDays {
		have[d] = true
	}
	want := true
	for _, d := range weeklyOffDays {
		if !have[d] {
			want = false
		}
	}
	if want && len(current.WeeklyOffDays) == len(weeklyOffDays) {
		return nil
	}
	days := append([]int{}, weeklyOffDays...)
	sort.Ints(days)
	input := settingsRoundTrip(current)
	input.WeeklyOffDays = &days
	if _, err := r.svc.school.SaveSettings(r.ctx, r.admin, input); err != nil {
		return fmt.Errorf("set the weekly off days: %w", err)
	}
	r.note("weekly off days set to Friday and Saturday (they were %v)", current.WeeklyOffDays)
	r.report.Created["weekly_off_days"]++
	return nil
}

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func dedupe(xs []string) []string {
	out := []string{}
	for _, x := range xs {
		if !contains(out, x) {
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

func noRows(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no rows in result set")
}
