package showcase

import (
	"errors"
	"fmt"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/attendance"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/fees"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/notices"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/staff"
)

// attendanceWeeks is how much of the register is filled in: four weeks of
// school days up to yesterday, so today's register is still open for a
// teacher to take during the demonstration.
const attendanceWeeks = 4

// schoolDays are the past teaching days, most recent first, skipping the
// weekly off days (Friday and Saturday).
func (r *run) schoolDays(weeks int) []time.Time {
	off := map[time.Weekday]bool{time.Friday: true, time.Saturday: true}
	days := []time.Time{}
	for back := 1; back <= weeks*7; back++ {
		day := r.today.AddDate(0, 0, -back)
		if off[day.Weekday()] {
			continue
		}
		days = append(days, day)
	}
	return days
}

// attendance fills the register for the past four weeks. Each section keeps
// between 92 and 96 per cent present, with a few pupils who are often late
// and one who has stopped coming, so the analytics and the absence alerts
// have something real to show.
func (r *run) attendance() error {
	p := r.plan
	days := r.schoolDays(attendanceWeeks)
	bySection := map[string][]student{}
	for _, st := range p.students {
		key := fmt.Sprintf("%d/%s", st.grade, st.section)
		bySection[key] = append(bySection[key], st)
	}
	for _, sec := range p.sections() {
		key := fmt.Sprintf("%d/%s", sec.class.grade, sec.letter)
		roster := bySection[key]
		if len(roster) == 0 {
			continue
		}
		sectionID := sec.id
		for i, day := range days {
			// A day already taken is left exactly as it is.
			var taken int64
			if err := r.tx.Raw(`SELECT count(*) FROM student_attendance
WHERE section_id = ? AND attendance_date = ?`, sectionID, day.Format(time.DateOnly)).Row().Scan(&taken); err != nil {
				return err
			}
			if taken > 0 {
				continue
			}
			entries := make([]attendance.RosterEntry, 0, len(roster))
			for seat, st := range roster {
				entries = append(entries, attendance.RosterEntry{
					StudentID: st.id, Status: markOf(seat, i, len(roster)),
				})
			}
			if _, err := r.svc.attendance.SaveRoster(r.ctx, r.admin, attendance.RosterInput{
				SessionID: p.session, SectionID: sectionID,
				AttendanceDate: day.Format(time.DateOnly), Entries: entries,
			}); err != nil {
				return fmt.Errorf("register for %s on %s: %w", key, day.Format(time.DateOnly), err)
			}
			r.report.Created["attendance_day"]++
		}
	}
	// The teachers' own register, for the same days. One teacher took three
	// days of approved sick leave, which is the only way a day may be
	// marked as leave.
	onLeave, err := r.staffLeave(days)
	if err != nil {
		return err
	}
	for _, spec := range staffSpecs {
		employee := p.employees[spec.code]
		if employee == "" || spec.kind != "teacher" {
			continue
		}
		for i, day := range days {
			var taken int64
			if err := r.tx.Raw(`SELECT count(*) FROM teacher_attendance
WHERE employee_id = ? AND attendance_date = ?`, employee, day.Format(time.DateOnly)).Row().Scan(&taken); err != nil {
				return err
			}
			if taken > 0 {
				continue
			}
			status := "present"
			switch {
			case onLeave[employee+"|"+day.Format(time.DateOnly)]:
				status = "leave"
			case (i*3+len(spec.code))%31 == 0:
				status = "absent"
			}
			if _, err := r.svc.teacherAtt.Record(r.ctx, r.admin, attendance.RecordInput{
				SessionID: p.session, EmployeeID: employee,
				AttendanceDate: day.Format(time.DateOnly), Status: status,
			}); err != nil {
				return fmt.Errorf("staff register for %s: %w", spec.code, err)
			}
			r.report.Created["staff_attendance"]++
		}
	}
	return nil
}

// staffLeave records three days of approved sick leave for one teacher and
// reports which employee and date each leave day belongs to.
func (r *run) staffLeave(days []time.Time) (map[string]bool, error) {
	p := r.plan
	out := map[string]bool{}
	if len(days) < 8 {
		return out, nil
	}
	employee := p.employees["SHOW-T05"]
	if employee == "" {
		return out, nil
	}
	// The three school days ending a week ago.
	window := days[5:8]
	from, to := window[len(window)-1], window[0]
	if _, err := r.ensure("leave", ref("leave", "SHOW-T05"), func() (string, error) {
		leave, err := r.svc.staff.RequestLeave(r.ctx, r.admin, employee, false, staff.LeaveInput{
			StartsOn: from.Format(time.DateOnly), EndsOn: to.Format(time.DateOnly),
			LeaveType: "sick", Reason: "Fever; a medical certificate was handed in to the office.",
		})
		if err != nil {
			return "", err
		}
		decided, err := r.svc.staff.DecideLeave(r.ctx, r.admin, leave.ID, "approved")
		if err != nil {
			return "", err
		}
		return decided.ID, nil
	}); err != nil {
		return nil, fmt.Errorf("sick leave for SHOW-T05: %w", err)
	}
	var approved int64
	if err := r.tx.Raw(`SELECT count(*) FROM employee_leaves WHERE employee_id = ? AND status = 'approved'
AND starts_on <= ? AND ends_on >= ?`, employee, to.Format(time.DateOnly), from.Format(time.DateOnly)).Row().Scan(&approved); err != nil {
		return nil, err
	}
	if approved == 0 {
		return out, nil
	}
	for _, day := range window {
		out[employee+"|"+day.Format(time.DateOnly)] = true
	}
	return out, nil
}

// markOf decides one pupil's mark on one day. It keeps a section between
// about 92 and 96 per cent present: most pupils attend, a few are late now
// and then, two are absent from time to time, and the last pupil on the
// roster stopped coming a fortnight ago.
func markOf(seat, dayBack, size int) string {
	switch {
	case seat == size-1 && dayBack < 10:
		return "absent" // has stopped coming; the alert should find them
	case (seat*7+dayBack*3)%37 == 0:
		return "absent"
	case (seat*5+dayBack)%29 == 0:
		return "late"
	default:
		return "present"
	}
}

// fees sets up the fee structure and collects some of it: monthly tuition
// for every class and a one-off examination fee, with most of the past
// months paid and this month still due.
func (r *run) fees() error {
	p := r.plan
	categories := map[string]string{}
	for _, c := range []struct{ code, en, bn, frequency string }{
		{"SHOW_TUITION", "Monthly tuition", "মাসিক বেতন", "monthly"},
		{"SHOW_EXAM", "Examination fee", "পরীক্ষার ফি", "one_time"},
	} {
		code := c.code
		id, err := r.ensure("fee_category", ref("fee_category", code), func() (string, error) {
			yes := true
			out, err := r.svc.fees.SaveCategory(r.ctx, r.admin, "", fees.CategoryInput{
				Code: code, NameEN: c.en, NameBN: c.bn, Frequency: c.frequency, IsActive: &yes,
			})
			return out.ID, err
		})
		if err != nil {
			return err
		}
		categories[c.code] = id
	}
	// Tuition rises with the class; the examination fee is the same for all.
	for i, cl := range p.classes {
		for _, c := range []struct {
			category string
			amount   float64
			dueDay   int
		}{
			{"SHOW_TUITION", 650 + float64(i)*100, 10},
			{"SHOW_EXAM", 350, 15},
		} {
			key := fmt.Sprintf("%s/%s", c.category, cl.name)
			if _, err := r.ensure("fee_structure", ref("fee_structure", key), func() (string, error) {
				yes := true
				out, err := r.svc.fees.SaveStructure(r.ctx, r.admin, "", fees.StructureInput{
					SessionID: p.session, ClassID: cl.id, CategoryID: categories[c.category],
					Amount: c.amount, DueDay: c.dueDay, IsActive: &yes, LateFine: 50,
				})
				return out.ID, err
			}); err != nil {
				return err
			}
		}
	}
	// Dues for the last three months, this one included.
	months := []time.Time{}
	for back := 2; back >= 0; back-- {
		m := r.today.AddDate(0, -back, 0)
		months = append(months, time.Date(m.Year(), m.Month(), 1, 0, 0, 0, 0, time.UTC))
	}
	for _, cl := range p.classes {
		for _, month := range months {
			result, err := r.svc.fees.GenerateDues(r.ctx, r.admin, fees.GenerateInput{
				SessionID: p.session, ClassID: cl.id,
				Period: month.Format("2006-01"), IncludeOneTime: month.Equal(months[0]),
			})
			if err != nil {
				return fmt.Errorf("fee dues for %s %s: %w", cl.name, month.Format("2006-01"), err)
			}
			r.report.Created["student_fee"] += int(result.Created)
		}
	}
	// Collect most of what is due before this month. Three pupils in ten
	// are left owing, so the dues report and the reminders are not empty.
	for i, st := range p.students {
		if i%10 < 3 {
			continue
		}
		dues, err := r.svc.fees.ListDues(r.ctx, fees.Query{
			SessionID: p.session, StudentID: st.id, Status: "unpaid", Page: 1, PageSize: 50,
		})
		if err != nil {
			return err
		}
		for _, due := range dues.Items {
			if due.DueDate >= r.today.Format(time.DateOnly) || due.Balance <= 0 {
				continue
			}
			paidOn := due.DueDate
			if parsed, err := time.Parse(time.DateOnly, due.DueDate); err == nil {
				paidOn = parsed.AddDate(0, 0, -(i % 5)).Format(time.DateOnly)
			}
			key := st.admitNo + "/" + due.ID
			method := []string{"cash", "bkash", "nagad", "bank"}[i%4]
			if _, err := r.ensure("payment", ref("payment", key), func() (string, error) {
				receipt, err := r.svc.fees.RecordPayment(r.ctx, r.admin, fees.PaymentInput{
					StudentID: st.id, Amount: due.Balance,
					Method:         method,
					Reference:      paymentReference(method, key),
					PaidOn:         paidOn,
					IdempotencyKey: stableUUID(key),
					FeeIDs:         []string{due.ID},
				})
				if err != nil {
					return "", err
				}
				return receipt.Payment.ID, nil
			}); err != nil {
				return fmt.Errorf("fee payment for %s: %w", st.admitNo, err)
			}
		}
	}
	// A month of salaries and running costs, so the ledger is not only
	// income.
	month := r.today.AddDate(0, 0, -5)
	for i, e := range []struct {
		category, description string
		amount                float64
	}{
		{"salary", "Staff salaries", 412000},
		{"utilities", "Electricity, water and internet", 18400},
		{"maintenance", "Classroom repairs and cleaning", 9600},
	} {
		key := fmt.Sprintf("%s/%s", e.category, month.Format("2006-01"))
		if _, err := r.ensure("ledger", ref("ledger", key), func() (string, error) {
			entry, err := r.svc.fees.SaveEntry(r.ctx, r.admin, fees.EntryInput{
				EntryType: "expense", Category: e.category, Amount: e.amount,
				EntryDate: month.AddDate(0, 0, -i).Format(time.DateOnly), Description: e.description,
			})
			return entry.ID, err
		}); err != nil {
			return err
		}
	}
	return nil
}

// notices publishes the notice board and the events calendar: one notice on
// the public page, one marked important for guardians, and the dates of the
// coming annual examination.
func (r *run) notices() error {
	board := []struct {
		slug, titleEN, titleBN, bodyEN, bodyBN, priority string
		roles                                            []string
		public                                           bool
		daysAgo                                          int
	}{
		{
			"annual-exam-dates", "Annual examination begins later this month",
			"এই মাসের শেষ দিকে বার্ষিক পরীক্ষা শুরু",
			"The annual examination routine is published. Admit cards are available from the class teacher once this month's fees are cleared.",
			"বার্ষিক পরীক্ষার সময়সূচি প্রকাশিত হয়েছে। এই মাসের বেতন পরিশোধের পর শ্রেণি শিক্ষকের কাছ থেকে প্রবেশপত্র সংগ্রহ করা যাবে।",
			"important", []string{"head_teacher", "teacher", "student", "guardian"}, true, 2,
		},
		{
			"half-yearly-results", "Half yearly results are published",
			"অর্ধবার্ষিক পরীক্ষার ফল প্রকাশিত",
			"Results for classes six and nine are on the results page. Guardians may discuss them with the class teacher on Thursday afternoon.",
			"ষষ্ঠ ও নবম শ্রেণির ফলাফল ফল পাতায় দেখা যাবে। অভিভাবকগণ বৃহস্পতিবার বিকেলে শ্রেণি শিক্ষকের সঙ্গে আলোচনা করতে পারবেন।",
			"normal", []string{"head_teacher", "teacher", "student", "guardian"}, true, 5,
		},
		{
			"fees-reminder", "Please clear this month's tuition by the tenth",
			"১০ তারিখের মধ্যে এই মাসের বেতন পরিশোধ করুন",
			"Tuition may be paid at the office counter or by bKash, Nagad or bank transfer. A late fine applies after the tenth.",
			"বেতন অফিস কাউন্টারে অথবা বিকাশ, নগদ বা ব্যাংক ট্রান্সফারে পরিশোধ করা যাবে। ১০ তারিখের পর বিলম্ব ফি যোগ হবে।",
			"normal", []string{"student", "guardian", "accountant"}, false, 3,
		},
		{
			"staff-meeting", "Staff meeting on Sunday at half past two",
			"রবিবার দুপুর আড়াইটায় শিক্ষক সভা",
			"All teachers are asked to the library hall to settle the annual examination duties and the invigilation roster.",
			"বার্ষিক পরীক্ষার দায়িত্ব ও পরিদর্শন তালিকা চূড়ান্ত করতে সকল শিক্ষককে গ্রন্থাগার কক্ষে উপস্থিত থাকার জন্য বলা হচ্ছে।",
			"urgent", []string{"head_teacher", "teacher"}, false, 1,
		},
	}
	for _, n := range board {
		if _, err := r.ensure("notice", ref("notice", n.slug), func() (string, error) {
			saved, err := r.svc.notices.Save(r.ctx, r.admin, "", notices.NoticeInput{
				TitleEN: n.titleEN, TitleBN: n.titleBN, BodyEN: n.bodyEN, BodyBN: n.bodyBN,
				Priority: n.priority, AudienceRoles: n.roles, ShowPublic: n.public,
			})
			if err != nil {
				return "", err
			}
			at := r.today.AddDate(0, 0, -n.daysAgo).Format(time.DateOnly) + "T09:00:00Z"
			if _, err := r.svc.notices.Publish(r.ctx, r.admin, saved.ID, notices.PublishInput{PublishAt: &at}); err != nil {
				return "", err
			}
			return saved.ID, nil
		}); err != nil {
			return fmt.Errorf("notice %s: %w", n.slug, err)
		}
	}
	calendar := []struct {
		slug, titleEN, titleBN, kind string
		from, length                 int
	}{
		{"guardian-meeting", "Guardian meeting", "অভিভাবক সভা", "meeting", 4, 0},
		{"annual-sports", "Annual sports day", "বার্ষিক ক্রীড়া দিবস", "event", 11, 0},
		{"victory-day", "Victory Day holiday", "বিজয় দিবসের ছুটি", "holiday", 16, 0},
		{"annual-exam", "Annual examination", "বার্ষিক পরীক্ষা", "exam", 21, 8},
	}
	for _, e := range calendar {
		start := r.today.AddDate(0, 0, e.from)
		if _, err := r.ensure("event", ref("event", e.slug+"/"+start.Format("2006")), func() (string, error) {
			saved, err := r.svc.notices.SaveEvent(r.ctx, r.admin, "", notices.EventInput{
				TitleEN: e.titleEN, TitleBN: e.titleBN, Kind: e.kind,
				StartsOn: start.Format(time.DateOnly), EndsOn: start.AddDate(0, 0, e.length).Format(time.DateOnly),
				Location:      "School campus",
				AudienceRoles: []string{"head_teacher", "teacher", "student", "guardian", "accountant"},
			})
			if err != nil {
				return "", err
			}
			if _, err := r.svc.notices.SetEventStatus(r.ctx, r.admin, saved.ID, "published"); err != nil {
				return "", err
			}
			return saved.ID, nil
		}); err != nil {
			return fmt.Errorf("event %s: %w", e.slug, err)
		}
	}
	return nil
}

var errNoDiaryTeacher = errors.New("no teacher could write the class diary")

// paymentReference is the transaction number a cashless payment is recorded
// against; a payment over the counter has none.
func paymentReference(method, key string) string {
	if method == "cash" {
		return ""
	}
	prefix := map[string]string{"bkash": "BKS", "nagad": "NGD", "bank": "DEP"}[method]
	return fmt.Sprintf("%s%08d", prefix, hashKey(key)%100000000)
}
