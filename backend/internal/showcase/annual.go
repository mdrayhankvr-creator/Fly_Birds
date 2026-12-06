package showcase

import (
	"errors"
	"fmt"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/blueprints"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/fees"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/routine"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/routine/planner"
)

// annualTerm is the examination the school is about to sit.
const annualTerm = "Annual Examination"

// examSittings are the two shifts of an examination day.
var examSittings = []routine.SittingInput{
	{Name: "Morning", NameBN: "সকাল", StartTime: "10:00", EndTime: "13:00"},
	{Name: "Afternoon", NameBN: "বিকাল", StartTime: "14:00", EndTime: "17:00"},
}

// examined tells whether a subject has a written paper. Physical education
// and arts are assessed in class, so they have none, and neither has a
// subject the school keeps on a class without teaching it.
func examined(sub *planSubject) bool {
	if spec, ok := subjectSpecOf(sub.code); ok && spec.single && spec.family != "ict" {
		return false
	}
	return sub.periods > 0
}

// annual publishes the routine of the coming annual examination and makes
// the admit cards available: the routine is drafted, placed by the exam
// planner, then submitted, approved and published, which is what lets a
// pupil see their own exam routine and admit card. Cards are withheld from
// pupils who still owe fees, and a few are released by hand so both states
// can be shown.
func (r *run) annual() error {
	p := r.plan
	// The examination has to sit inside the academic session, and long
	// enough that every class's papers fit two sittings a day.
	var sessionEnd string
	if err := r.scan(&sessionEnd, "SELECT to_char(end_date,'YYYY-MM-DD') FROM academic_sessions WHERE id = ?", p.session); err != nil {
		return err
	}
	last, err := time.Parse(time.DateOnly, sessionEnd)
	if err != nil {
		return fmt.Errorf("read the end of session %s: %w", SessionName, err)
	}
	start := r.today.AddDate(0, 0, 7)
	end := last
	if !end.After(start.AddDate(0, 0, 13)) {
		start = end.AddDate(0, 0, -20)
	}
	if !start.After(r.today) {
		start = r.today.AddDate(0, 0, 1)
	}
	if !end.After(start) {
		r.note("the annual examination was not set up: session %s ends on %s, too soon to hold it", SessionName, sessionEnd)
		return nil
	}
	termID, err := r.ensure("exam_term", ref("term", annualTerm), func() (string, error) {
		term, err := r.svc.blueprints.SaveTerm(r.ctx, r.admin, "", blueprints.TermInput{
			SessionID: p.session, Name: annualTerm, Kind: "term",
			StartsOn: start.Format(time.DateOnly), EndsOn: end.Format(time.DateOnly),
		})
		return term.ID, err
	})
	if err != nil {
		return err
	}
	// A published routine for this term already: nothing to do.
	terms, err := r.svc.terms.ListTerms(r.ctx, p.session)
	if err != nil {
		return err
	}
	for _, t := range terms {
		if t.TermID != termID {
			continue
		}
		for _, v := range t.Versions {
			if v.Status == "published" {
				return r.admitCards(termID)
			}
		}
	}
	version, err := r.ensure("exam_routine", ref("exam_routine", annualTerm), func() (string, error) {
		v, err := r.svc.terms.CreateVersion(r.ctx, r.admin, routine.VersionInput{
			TermID: termID, StartsOn: start.Format(time.DateOnly), EndsOn: end.Format(time.DateOnly),
			Instructions: "Be seated fifteen minutes before the paper begins. Bring your admit card and your own pen; " +
				"calculators and mobile telephones are not allowed in the hall.",
			Duration: 180,
		})
		return v.ID, err
	})
	if err != nil {
		return fmt.Errorf("create the annual routine: %w", err)
	}
	current, err := r.svc.terms.GetVersion(r.ctx, version)
	if err != nil {
		return err
	}
	if current.Status != "draft" {
		return r.admitCards(termID)
	}
	// The two sittings of an examination day.
	if len(current.Sittings) == 0 {
		for _, sitting := range examSittings {
			if _, err := r.svc.terms.SaveSitting(r.ctx, r.admin, version, "", sitting); err != nil {
				return fmt.Errorf("add the %s sitting: %w", sitting.Name, err)
			}
		}
	}
	// One paper for every examined subject of every class. Creating the
	// version already drafts a paper for every subject the classes teach,
	// so the ones that are assessed in class rather than examined — physical
	// education, arts, and anything the school keeps without teaching it —
	// are taken off again.
	current, err = r.svc.terms.GetVersion(r.ctx, version)
	if err != nil {
		return err
	}
	wanted := map[string]*planSubject{}
	for _, cl := range p.classes {
		for _, sub := range cl.subjects {
			if examined(sub) {
				wanted[cl.id+"|"+sub.id] = sub
			}
		}
	}
	have := map[string]bool{}
	for _, paper := range current.Papers {
		key := paper.ClassID + "|" + paper.SubjectID
		if wanted[key] == nil {
			if _, err := r.svc.terms.DeletePaper(r.ctx, r.admin, version, paper.ID); err != nil {
				return fmt.Errorf("remove a paper that is not examined: %w", err)
			}
			r.report.Created["exam_paper_removed"]++
			continue
		}
		have[key] = true
	}
	for _, cl := range p.classes {
		duration := 150
		if cl.grade >= 9 {
			duration = 180
		}
		for _, sub := range cl.subjects {
			if !examined(sub) || have[cl.id+"|"+sub.id] {
				continue
			}
			if _, err := r.svc.terms.AddPaper(r.ctx, r.admin, version, routine.PaperInput{
				ClassID: cl.id, SubjectID: sub.id,
				Kind: "theory", PaperNo: 1, Duration: duration,
			}); err != nil {
				return fmt.Errorf("add the %s %s paper: %w", cl.name, sub.nameEN, err)
			}
			r.report.Created["exam_paper"]++
		}
	}
	// The exam planner places every paper in a sitting and a room, and gives
	// each room in use an invigilator.
	generated, err := r.svc.terms.Generate(r.ctx, r.admin, version)
	if err != nil {
		return fmt.Errorf("place the annual papers: %w", err)
	}
	if len(generated.Report.Unplaced) > 0 {
		return fmt.Errorf("the exam planner left %d papers unplaced, the first being %s",
			len(generated.Report.Unplaced), generated.Report.Unplaced[0].Reason)
	}
	if hard := planner.Hard(generated.Version.Issues); len(hard) > 0 {
		return fmt.Errorf("the exam planner left %d problems, the first being %s: %s", len(hard), hard[0].Code, hard[0].Message)
	}
	r.report.Created["exam_duty"] += generated.Report.Duties
	for _, to := range []string{"submitted", "approved", "published"} {
		reason := "Checked against the syllabus, the room capacities and the invigilation roster."
		if _, err := r.svc.terms.Move(r.ctx, r.admin, version, to, reason); err != nil {
			var issues *routine.IssuesError
			if errors.As(err, &issues) && len(issues.Issues) > 0 {
				return fmt.Errorf("the annual routine could not be %s: %s (%s)", to, issues.Issues[0].Code, issues.Issues[0].Message)
			}
			return fmt.Errorf("move the annual routine to %s: %w", to, err)
		}
	}
	r.report.Created["exam_routine_published"]++
	return r.admitCards(termID)
}

// admitCards turns the admit cards on: the rules printed on the card, cards
// withheld while fees are owed, and a handful released by hand so the
// released and the withheld card are both on show.
func (r *run) admitCards(termID string) error {
	// Nothing here renders a card: the rules, the fee hold and a release are
	// rows, and the web application draws the card from them when somebody
	// asks for it. So this does not ask AdmitService.Available, which
	// reports whether a document renderer is attached.
	settings, err := r.svc.admit.Settings(r.ctx)
	if err != nil {
		return err
	}
	if settings.RulesEN == "" || !settings.WithholdForDues {
		cutoff := r.today.Format(time.DateOnly)
		if _, err := r.svc.admit.SaveSettings(r.ctx, routine.AdmitActor{ID: r.admin, Role: "admin"}, routine.AdmitSettings{
			RulesEN: "Bring this card to every paper. Be seated fifteen minutes before the paper begins. " +
				"Mobile telephones and calculators are not allowed in the examination hall.",
			RulesBN: "প্রতিটি পরীক্ষায় এই প্রবেশপত্র সঙ্গে আনতে হবে। পরীক্ষা শুরুর পনেরো মিনিট আগে আসন গ্রহণ করতে হবে। " +
				"পরীক্ষার হলে মোবাইল ফোন ও ক্যালকুলেটর নিষিদ্ধ।",
			WithholdForDues: true, DuesCutoff: &cutoff,
		}); err != nil {
			return fmt.Errorf("admit card settings: %w", err)
		}
		r.report.Created["admit_settings"]++
	}
	// Two pupils who owe fees have their card released by the office, with
	// the reason recorded.
	released := 0
	for _, st := range r.plan.students {
		if released >= 2 {
			break
		}
		dues, err := r.svc.fees.ListDues(r.ctx, fees.Query{
			SessionID: r.plan.session, StudentID: st.id, Status: "unpaid", Page: 1, PageSize: 5,
		})
		if err != nil {
			return err
		}
		if len(dues.Items) == 0 {
			continue
		}
		var already int64
		if err := r.tx.Raw("SELECT count(*) FROM admit_card_releases WHERE term_id = ? AND student_id = ?", termID, st.id).Row().Scan(&already); err != nil {
			return err
		}
		if already > 0 {
			released++
			continue
		}
		if err := r.svc.admit.Release(r.ctx, routine.AdmitActor{ID: r.admin, Role: "admin"}, termID, st.id,
			"Guardian has agreed a date to clear the balance."); err != nil {
			return fmt.Errorf("release the admit card of %s: %w", st.admitNo, err)
		}
		released++
		r.report.Created["admit_release"]++
	}
	return nil
}
