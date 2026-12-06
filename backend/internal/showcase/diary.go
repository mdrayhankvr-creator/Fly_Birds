package showcase

import (
	"fmt"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/diary"
)

// diaryLessons are the topics the Bangla diary records, newest first.
var diaryLessons = []struct{ topic, notes, homework string }{
	{
		"Poetry: reading and meaning",
		"We read the poem aloud twice and talked through the difficult words together.",
		"Learn the first eight lines by heart and write the meaning of five new words.",
	},
	{
		"Composition: writing a letter",
		"Worked through the parts of a letter on the board; pairs checked each other's drafts.",
		"Write a letter to a friend describing your village, about one page.",
	},
	{
		"Grammar: verbs and tenses",
		"Practised changing sentences between the present and the past tense.",
		"Exercise 4.2, questions one to ten in the exercise book.",
	},
}

// diary writes the class diary for every section's Bangla lessons over the
// last three school days and publishes it, so teachers see what they wrote
// and pupils and guardians see the homework. On the newest Class Six A page
// a pupil asks a question and the teacher answers it.
func (r *run) diary() error {
	p := r.plan
	alloc, err := r.allocation()
	if err != nil {
		return err
	}
	days := r.schoolDays(1)
	if len(days) > len(diaryLessons) {
		days = days[:len(diaryLessons)]
	}
	var thread struct{ diaryID, studentUser, studentID, teacherUser string }
	for _, cl := range p.classes {
		bangla := cl.subject("101")
		if bangla == nil {
			r.note("%s has no Bangla subject, so it has no class diary", cl.name)
			continue
		}
		for _, sec := range cl.sections {
			author := alloc.teacherOfSection(sec, bangla)
			teacherUser := p.users[author]
			if teacherUser == "" {
				return fmt.Errorf("the Bangla teacher of %s %s has no login", cl.name, sec.name)
			}
			for i, day := range days {
				lesson := diaryLessons[i]
				key := fmt.Sprintf("%d/%s/%s", cl.grade, sec.letter, day.Format(time.DateOnly))
				id, err := r.ensure("diary", ref("diary", key), func() (string, error) {
					saved, err := r.svc.diary.Save(r.ctx, teacherUser, "", diary.DiaryInput{
						SectionID: sec.id, SubjectID: bangla.id, DiaryDate: day.Format(time.DateOnly),
						LessonTopics: lesson.topic, ClassNotes: lesson.notes, Homework: lesson.homework,
					})
					if err != nil {
						return "", err
					}
					if _, err := r.svc.diary.Publish(r.ctx, teacherUser, saved.ID); err != nil {
						return "", err
					}
					return saved.ID, nil
				})
				if err != nil {
					return fmt.Errorf("diary for %s: %w", key, err)
				}
				if i == 0 && cl.grade == 6 && sec.letter == "A" {
					thread.diaryID, thread.teacherUser = id, teacherUser
					for _, st := range p.students {
						if st.grade == 6 && st.section == "A" && st.userID != "" && st.roll == 1 {
							thread.studentUser, thread.studentID = st.userID, st.id
						}
					}
				}
			}
		}
	}
	if thread.diaryID == "" || thread.studentUser == "" {
		r.note("no diary conversation was added: the Class Six A diary or its first pupil's login is missing")
		return nil
	}
	// A pupil's question and the teacher's answer, the way the diary page
	// shows a conversation.
	question, err := r.ensure("diary_comment", ref("diary_comment", "question"), func() (string, error) {
		c, err := r.svc.diary.PostComment(r.ctx,
			diary.Viewer{UserID: thread.studentUser, Role: "student", StudentID: thread.studentID},
			thread.diaryID, "",
			"Sir, should we write the meanings of the new words in the exercise book or in the textbook margin?")
		return c.ID, err
	})
	if err != nil {
		return fmt.Errorf("the pupil's diary question: %w", err)
	}
	if _, err := r.ensure("diary_comment", ref("diary_comment", "reply"), func() (string, error) {
		c, err := r.svc.diary.PostComment(r.ctx,
			diary.Viewer{UserID: thread.teacherUser, Role: "teacher"},
			thread.diaryID, question,
			"In the exercise book please, with the line number beside each word. Bring it to Sunday's lesson.")
		return c.ID, err
	}); err != nil {
		return fmt.Errorf("the teacher's diary reply: %w", err)
	}
	return nil
}
