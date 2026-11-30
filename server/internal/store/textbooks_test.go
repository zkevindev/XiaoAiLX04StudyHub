package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"strings"
	"testing"
	"time"
)

func textbookFixture(t *testing.T, s *Store, term string) Textbook {
	t.Helper()
	b, err := s.CreateTextbook(Textbook{Title: "合成教材", SchoolGrade: 1, Semester: term, Subject: "chinese", Publisher: "测试出版社", SHA256: strings.Repeat("a", 64), SizeBytes: 100, PageCount: 10, FileName: "fixture.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func lessonFixture(b Textbook) TextbookLesson {
	return TextbookLesson{TextbookID: b.ID, Title: "第一课", Unit: "第一单元", PageStart: 2, PageEnd: 3, BodyText: "小河和白云。", Characters: []TextbookWord{{Word: "河", Pinyin: "hé"}}, Words: []TextbookWord{{Word: "小河", Pinyin: "xiǎo hé"}}, SourceMethod: "manual"}
}
func TestTextbookPublicationRevisionAndOwnedWordLists(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.MigrateTextbooks(); err != nil {
		t.Fatal(err)
	}
	original, err := s.CreateWordList(WordList{Subject: "chinese", Title: "家长原始表", GradeLevel: "primary_low", SchoolGrade: 1, Semester: "first", IsActive: true, Items: json.RawMessage(`[{"word":"保留"}]`)})
	if err != nil {
		t.Fatal(err)
	}
	b := textbookFixture(t, s, "first")
	p, _ := curriculum.NewProfile(1, "first")
	books, err := s.ListTextbooks(&p, false)
	if err != nil || len(books) != 0 {
		t.Fatal("unconfirmed visible")
	}
	input := lessonFixture(b)
	input.Status = "published"
	input.WordListID = original.ID
	l, err := s.CreateTextbookLesson(input)
	if err != nil || l.Status != "draft" || l.WordListID != 0 || l.Revision != 1 {
		t.Fatalf("draft bypass %+v %v", l, err)
	}
	if _, err = s.PublishTextbookLesson(b.ID, l.ID, 1); !errors.Is(err, ErrTextbookUnconfirmed) {
		t.Fatalf("unconfirmed published: %v", err)
	}
	yes := true
	b, err = s.PatchTextbook(b.ID, TextbookMetadataPatch{Confirmed: &yes})
	if err != nil {
		t.Fatal(err)
	}
	if visible, _ := s.ListTextbookLessons(b.ID, false); len(visible) != 0 {
		t.Fatal("draft visible")
	}
	l, err = s.PublishTextbookLesson(b.ID, l.ID, 1)
	if err != nil || l.WordListID <= 0 || l.WordListID == original.ID || l.Status != "published" {
		t.Fatalf("publish %+v %v", l, err)
	}
	again, err := s.PublishTextbookLesson(b.ID, l.ID, 1)
	if err != nil || again.WordListID != l.WordListID {
		t.Fatal("publish retry not idempotent", err)
	}
	list, err := s.GetWordList(l.WordListID)
	if err != nil || !list.IsActive || list.Subject != "chinese" || list.SchoolGrade != 1 || list.Semester != "first" {
		t.Fatalf("wrong generated list %+v %v", list, err)
	}
	if b, err = s.GetTextbook(b.ID, false); err != nil || b.LessonCount != 1 {
		t.Fatalf("published count %+v %v", b, err)
	}
	expected := l.Revision
	input.Title = "已修改"
	l, err = s.UpdateTextbookLesson(b.ID, l.ID, input, &expected)
	if err != nil || l.Status != "draft" || l.Revision != 2 {
		t.Fatalf("edit %+v %v", l, err)
	}
	list, _ = s.GetWordList(l.WordListID)
	if list.IsActive {
		t.Fatal("edited published list remained active")
	}
	if _, err = s.PublishTextbookLesson(b.ID, l.ID, 1); !errors.Is(err, ErrTextbookConflict) {
		t.Fatal("stale publish accepted", err)
	}
	if _, err = s.UpdateTextbookLesson(b.ID, l.ID, input, &expected); !errors.Is(err, ErrTextbookConflict) {
		t.Fatal("stale edit accepted", err)
	}
	l, err = s.PublishTextbookLesson(b.ID, l.ID, 2)
	if err != nil || l.WordListID != again.WordListID {
		t.Fatal("republish did not reuse owned list", err)
	}
	no := false
	if _, err = s.PatchTextbook(b.ID, TextbookMetadataPatch{Confirmed: &no}); err != nil {
		t.Fatal(err)
	}
	list, _ = s.GetWordList(l.WordListID)
	if list.IsActive {
		t.Fatal("unconfirmed list remained active")
	}
	if _, err = s.PatchTextbook(b.ID, TextbookMetadataPatch{Confirmed: &yes}); err != nil {
		t.Fatal(err)
	}
	if err = s.ArchiveTextbook(b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetTextbook(b.ID, false); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("archive visible")
	}
	list, _ = s.GetWordList(l.WordListID)
	if list.IsActive {
		t.Fatal("archived list remained active")
	}
	untouched, err := s.GetWordList(original.ID)
	if err != nil || !untouched.IsActive || untouched.Title != "家长原始表" || string(untouched.Items) != `[{"word":"保留"}]` {
		t.Fatalf("original parent list modified %+v %v", untouched, err)
	}
}
func TestTextbookProgressMonotonicAndValidation(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	b := textbookFixture(t, s, "second")
	yes := true
	_, _ = s.PatchTextbook(b.ID, TextbookMetadataPatch{Confirmed: &yes})
	l, _ := s.CreateTextbookLesson(lessonFixture(b))
	l, err = s.PublishTextbookLesson(b.ID, l.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	at := now.Add(-time.Minute).UnixMilli()
	p, applied, err := s.PutTextbookProgress(TextbookProgress{TextbookID: b.ID, Page: 7, LessonID: l.ID, UpdatedAtMS: at}, false, now)
	if err != nil || !applied || p.Page != 7 {
		t.Fatalf("initial progress %+v %v", p, err)
	}
	for _, old := range []int64{at - 1000, at} {
		p, applied, err = s.PutTextbookProgress(TextbookProgress{TextbookID: b.ID, Page: 2, UpdatedAtMS: old}, false, now)
		if err != nil || applied || p.Page != 7 || p.UpdatedAtMS != at {
			t.Fatalf("rollback %+v applied=%v err=%v", p, applied, err)
		}
	}
	p, applied, err = s.PutTextbookProgress(TextbookProgress{TextbookID: b.ID, Page: 3, UpdatedAtMS: at + 1}, false, now)
	if err != nil || !applied || p.Page != 3 {
		t.Fatal("intentional newer backwards reading rejected", err)
	}
	for _, input := range []TextbookProgress{{TextbookID: b.ID, Page: 0}, {TextbookID: b.ID, Page: 11}, {TextbookID: b.ID, Page: 1, LessonID: 99999}, {TextbookID: b.ID, Page: 1, UpdatedAtMS: -1}, {TextbookID: b.ID, Page: 1, UpdatedAtMS: now.Add(6 * time.Minute).UnixMilli()}} {
		if _, _, err := s.PutTextbookProgress(input, false, now); !errors.Is(err, ErrTextbookInvalid) {
			t.Fatalf("bad progress accepted %+v %v", input, err)
		}
	}
	draft, _ := s.CreateTextbookLesson(lessonFixture(b))
	if _, _, err := s.PutTextbookProgress(TextbookProgress{TextbookID: b.ID, Page: 1, LessonID: draft.ID}, false, now); !errors.Is(err, ErrTextbookInvalid) {
		t.Fatal("unpublished progress accepted")
	}
	other := textbookFixture(t, s, "first")
	otherL, _ := s.CreateTextbookLesson(lessonFixture(other))
	_, _ = s.PatchTextbook(other.ID, TextbookMetadataPatch{Confirmed: &yes})
	otherL, _ = s.PublishTextbookLesson(other.ID, otherL.ID, 1)
	if _, _, err := s.PutTextbookProgress(TextbookProgress{TextbookID: b.ID, Page: 1, LessonID: otherL.ID}, false, now); !errors.Is(err, ErrTextbookInvalid) {
		t.Fatal("foreign book lesson accepted")
	}
}
func TestTextbookLessonValidationBoundaries(t *testing.T) {
	b := Textbook{ID: 1}
	valid := lessonFixture(b)
	for _, edit := range []func(*TextbookLesson){func(l *TextbookLesson) { l.PageStart = 0 }, func(l *TextbookLesson) { l.PageEnd = 11 }, func(l *TextbookLesson) { l.BodyText = strings.Repeat("字", 10001) }, func(l *TextbookLesson) { l.Characters = []TextbookWord{{Word: "两个"}} }, func(l *TextbookLesson) { l.Words = []TextbookWord{{Word: "ABC"}} }, func(l *TextbookLesson) { l.Words = []TextbookWord{{Word: "河"}, {Word: "河"}} }, func(l *TextbookLesson) { l.SourceMethod = "fake" }} {
		l := valid
		edit(&l)
		if err := ValidateTextbookLesson(&l, 10); !errors.Is(err, ErrTextbookInvalid) {
			t.Fatalf("invalid lesson %+v accepted", l)
		}
	}
	l := valid
	l.Characters = nil
	l.Words = nil
	if err := ValidateTextbookLesson(&l, 10); err != nil || l.Characters == nil || l.Words == nil {
		t.Fatal("empty draft rejected", err)
	}
}
