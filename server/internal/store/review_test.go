package store

import (
	"testing"
	"time"
)

func TestMistakeReviewUsesOneThreeSevenDayIntervals(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	child, err := st.GetChildProfile(1)
	if err != nil {
		t.Fatal(err)
	}
	p := child.CurriculumProfile()
	m, err := st.AddMistakeForChild(child.ID, Mistake{Subject: "math", GradeLevel: p.LegacyLevel(), SchoolGrade: p.SchoolGrade, Semester: p.Semester, Question: "7 × 8 = ?", UserAnswer: "54", CorrectAnswer: "56"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 26, 18, 0, 0, 0, time.Local)
	count, resolved, next, err := st.AdvanceMistakeReviewForChild(m.ID, child.ID, p, true, now)
	if err != nil || count != 1 || resolved || next != now.AddDate(0, 0, 3).Format(reviewTimeLayout) {
		t.Fatalf("first review: count=%d resolved=%v next=%q err=%v", count, resolved, next, err)
	}
	secondAt, _ := time.ParseInLocation(reviewTimeLayout, next, time.Local)
	count, resolved, next, err = st.AdvanceMistakeReviewForChild(m.ID, child.ID, p, true, secondAt)
	if err != nil || count != 2 || resolved || next != secondAt.AddDate(0, 0, 7).Format(reviewTimeLayout) {
		t.Fatalf("second review: count=%d resolved=%v next=%q err=%v", count, resolved, next, err)
	}
	thirdAt, _ := time.ParseInLocation(reviewTimeLayout, next, time.Local)
	count, resolved, next, err = st.AdvanceMistakeReviewForChild(m.ID, child.ID, p, false, thirdAt)
	if err != nil || count != 0 || resolved || next != thirdAt.AddDate(0, 0, 1).Format(reviewTimeLayout) {
		t.Fatalf("forgotten review: count=%d resolved=%v next=%q err=%v", count, resolved, next, err)
	}
	restartAt, _ := time.ParseInLocation(reviewTimeLayout, next, time.Local)
	count, _, next, err = st.AdvanceMistakeReviewForChild(m.ID, child.ID, p, true, restartAt)
	if err != nil || count != 1 {
		t.Fatalf("restart first review: count=%d next=%q err=%v", count, next, err)
	}
	restartAt, _ = time.ParseInLocation(reviewTimeLayout, next, time.Local)
	count, _, next, err = st.AdvanceMistakeReviewForChild(m.ID, child.ID, p, true, restartAt)
	if err != nil || count != 2 {
		t.Fatalf("restart second review: count=%d next=%q err=%v", count, next, err)
	}
	restartAt, _ = time.ParseInLocation(reviewTimeLayout, next, time.Local)
	count, resolved, next, err = st.AdvanceMistakeReviewForChild(m.ID, child.ID, p, true, restartAt)
	if err != nil || count != 3 || !resolved || next != "" {
		t.Fatalf("mastery review: count=%d resolved=%v next=%q err=%v", count, resolved, next, err)
	}
	plan, err := st.GetReviewPlanForChild(child.ID, m.ID)
	if err != nil || !plan.Reviewed || plan.ReviewCount != 3 || plan.NextReviewAt != "" || plan.ReviewTodoID != 0 {
		t.Fatalf("stored mastery plan: %+v, %v", plan, err)
	}
}
