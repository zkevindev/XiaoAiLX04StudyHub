package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/xiaoailx04/studyhub/internal/curriculum"
)

var (
	ErrTextbookInvalid     = errors.New("教材信息不正确")
	ErrTextbookConflict    = errors.New("课程已被修改，请重新加载后核对")
	ErrTextbookUnconfirmed = errors.New("请先确认教材版本信息")
)

type Textbook struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	SchoolGrade int    `json:"school_grade"`
	Semester    string `json:"semester"`
	Subject     string `json:"subject"`
	Publisher   string `json:"publisher"`
	Edition     string `json:"edition"`
	ISBN        string `json:"isbn"`
	SourceURL   string `json:"source_url"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
	PageCount   int    `json:"page_count"`
	Confirmed   bool   `json:"confirmed"`
	PDFURL      string `json:"pdf_url"`
	LessonCount int    `json:"lesson_count"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	FileName    string `json:"-"`
}

type TextbookMetadataPatch struct {
	Title     *string `json:"title"`
	Publisher *string `json:"publisher"`
	Edition   *string `json:"edition"`
	ISBN      *string `json:"isbn"`
	SourceURL *string `json:"source_url"`
	Confirmed *bool   `json:"confirmed"`
}

type TextbookWord struct {
	Word   string `json:"word"`
	Pinyin string `json:"pinyin"`
	Note   string `json:"note"`
}
type TextbookLesson struct {
	ID               int64          `json:"id"`
	TextbookID       int64          `json:"textbook_id"`
	Title            string         `json:"title"`
	Unit             string         `json:"unit"`
	PageStart        int            `json:"page_start"`
	PageEnd          int            `json:"page_end"`
	PrintedPageLabel string         `json:"printed_page_label"`
	BodyText         string         `json:"body_text"`
	Characters       []TextbookWord `json:"characters"`
	Words            []TextbookWord `json:"words"`
	Status           string         `json:"status"`
	Revision         int64          `json:"revision"`
	WordListID       int64          `json:"word_list_id"`
	SourceMethod     string         `json:"source_method"`
	UpdatedAt        string         `json:"updated_at"`
}
type TextbookProgress struct {
	TextbookID  int64  `json:"textbook_id"`
	Page        int    `json:"page"`
	LessonID    int64  `json:"lesson_id"`
	UpdatedAtMS int64  `json:"updated_at_ms"`
	UpdatedAt   string `json:"updated_at"`
}

func (s *Store) MigrateTextbooks() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS textbooks(
 id INTEGER PRIMARY KEY AUTOINCREMENT,title TEXT NOT NULL,school_grade INTEGER NOT NULL DEFAULT 1,semester TEXT NOT NULL,subject TEXT NOT NULL DEFAULT 'chinese',
 publisher TEXT NOT NULL DEFAULT '',edition TEXT NOT NULL DEFAULT '',isbn TEXT NOT NULL DEFAULT '',source_url TEXT NOT NULL DEFAULT '',sha256 TEXT NOT NULL,size_bytes INTEGER NOT NULL,page_count INTEGER NOT NULL,file_name TEXT NOT NULL,
 confirmed INTEGER NOT NULL DEFAULT 0,archived INTEGER NOT NULL DEFAULT 0,created_at TEXT NOT NULL,updated_at TEXT NOT NULL);
 CREATE INDEX IF NOT EXISTS idx_textbooks_profile ON textbooks(school_grade,semester,confirmed,archived);
 CREATE TABLE IF NOT EXISTS textbook_lessons(
 id INTEGER PRIMARY KEY AUTOINCREMENT,textbook_id INTEGER NOT NULL,title TEXT NOT NULL,unit TEXT NOT NULL DEFAULT '',page_start INTEGER NOT NULL,page_end INTEGER NOT NULL,printed_page_label TEXT NOT NULL DEFAULT '',body_text TEXT NOT NULL DEFAULT '',characters_json TEXT NOT NULL DEFAULT '[]',words_json TEXT NOT NULL DEFAULT '[]',status TEXT NOT NULL DEFAULT 'draft',revision INTEGER NOT NULL DEFAULT 1,word_list_id INTEGER NOT NULL DEFAULT 0,source_method TEXT NOT NULL DEFAULT 'manual',updated_at TEXT NOT NULL);
 CREATE INDEX IF NOT EXISTS idx_textbook_lessons_book ON textbook_lessons(textbook_id,status,page_start,id);
 CREATE TABLE IF NOT EXISTS textbook_progress(textbook_id INTEGER PRIMARY KEY,page INTEGER NOT NULL,lesson_id INTEGER NOT NULL DEFAULT 0,updated_at_ms INTEGER NOT NULL,updated_at TEXT NOT NULL);`)
	return err
}

func textbookInvalid(message string) error { return fmt.Errorf("%w：%s", ErrTextbookInvalid, message) }
func ValidateTextbookMetadata(b Textbook) error {
	if b.SchoolGrade < 1 || b.SchoolGrade > 9 || (b.Subject != "chinese" && b.Subject != "english") || (b.Semester != "first" && b.Semester != "second") {
		return textbookInvalid("仅支持 1—9 年级语文或英语上下册教材")
	}
	if strings.TrimSpace(b.Title) == "" || utf8.RuneCountInString(b.Title) > 120 {
		return textbookInvalid("教材名称应为1到120字")
	}
	for _, value := range []string{b.Publisher, b.Edition} {
		if utf8.RuneCountInString(value) > 120 {
			return textbookInvalid("出版社或版本信息过长")
		}
	}
	if len(b.ISBN) > 40 || len(b.SourceURL) > 2000 {
		return textbookInvalid("ISBN或来源地址过长")
	}
	if b.SourceURL != "" {
		u, err := url.Parse(b.SourceURL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
			return textbookInvalid("来源地址应为http或https网页地址")
		}
	}
	return nil
}
func (s *Store) CreateTextbook(b Textbook) (Textbook, error) {
	b.Title = strings.TrimSpace(b.Title)
	b.Subject = strings.ToLower(strings.TrimSpace(b.Subject))
	if b.Subject == "" {
		b.Subject = "chinese"
	}
	if err := ValidateTextbookMetadata(b); err != nil {
		return b, err
	}
	if b.PageCount < 1 || b.PageCount > 200 || b.SizeBytes <= 0 || b.SizeBytes > 50<<20 || len(b.SHA256) != 64 || b.FileName == "" {
		return b, textbookInvalid("PDF文件信息不正确")
	}
	b.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	b.UpdatedAt = b.CreatedAt
	b.Confirmed = false
	result, err := s.db.Exec(`INSERT INTO textbooks(title,school_grade,semester,subject,publisher,edition,isbn,source_url,sha256,size_bytes,page_count,file_name,confirmed,created_at,updated_at)VALUES(?,?,?,?,?,?,?,?,?,?,?,?,0,?,?)`, b.Title, b.SchoolGrade, b.Semester, b.Subject, b.Publisher, b.Edition, b.ISBN, b.SourceURL, b.SHA256, b.SizeBytes, b.PageCount, b.FileName, b.CreatedAt, b.UpdatedAt)
	if err != nil {
		return b, err
	}
	b.ID, _ = result.LastInsertId()
	b.PDFURL = fmt.Sprintf("/api/v1/textbooks/%d/pdf", b.ID)
	return b, nil
}

type textbookScanner interface{ Scan(...any) error }
type textbookQuery interface{ QueryRow(string, ...any) *sql.Row }

const textbookColumns = `b.id,b.title,b.school_grade,b.semester,b.subject,b.publisher,b.edition,b.isbn,b.source_url,b.sha256,b.size_bytes,b.page_count,b.file_name,b.confirmed,b.created_at,b.updated_at,(SELECT COUNT(*) FROM textbook_lessons l JOIN word_lists w ON w.id=l.word_list_id AND w.is_active=1 AND w.subject=b.subject AND w.school_grade=b.school_grade AND w.semester=b.semester WHERE l.textbook_id=b.id AND l.status='published')`

func scanTextbook(row textbookScanner) (Textbook, error) {
	var b Textbook
	var confirmed int
	err := row.Scan(&b.ID, &b.Title, &b.SchoolGrade, &b.Semester, &b.Subject, &b.Publisher, &b.Edition, &b.ISBN, &b.SourceURL, &b.SHA256, &b.SizeBytes, &b.PageCount, &b.FileName, &confirmed, &b.CreatedAt, &b.UpdatedAt, &b.LessonCount)
	b.Confirmed = confirmed != 0
	b.PDFURL = fmt.Sprintf("/api/v1/textbooks/%d/pdf", b.ID)
	return b, err
}
func getTextbook(q textbookQuery, id int64, admin bool) (Textbook, error) {
	where := ""
	if !admin {
		where = " AND b.confirmed=1"
	}
	return scanTextbook(q.QueryRow("SELECT "+textbookColumns+" FROM textbooks b WHERE b.id=? AND b.archived=0"+where, id))
}
func (s *Store) GetTextbook(id int64, admin bool) (Textbook, error) {
	return getTextbook(s.db, id, admin)
}
func (s *Store) ListTextbooks(p *curriculum.Profile, admin bool) ([]Textbook, error) {
	query := "SELECT " + textbookColumns + " FROM textbooks b WHERE b.archived=0"
	args := []any{}
	if !admin {
		query += " AND b.confirmed=1"
	}
	if p != nil {
		query += " AND b.school_grade=?"
		args = append(args, p.SchoolGrade)
		if p.Semester != "all" {
			query += " AND b.semester=?"
			args = append(args, p.Semester)
		}
	}
	query += " ORDER BY b.id DESC"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Textbook, 0)
	for rows.Next() {
		b, err := scanTextbook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
func (s *Store) PatchTextbook(id int64, patch TextbookMetadataPatch) (Textbook, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Textbook{}, err
	}
	defer tx.Rollback()
	b, err := getTextbook(tx, id, true)
	if err != nil {
		return b, err
	}
	for dest, source := range map[*string]*string{&b.Title: patch.Title, &b.Publisher: patch.Publisher, &b.Edition: patch.Edition, &b.ISBN: patch.ISBN, &b.SourceURL: patch.SourceURL} {
		if source != nil {
			*dest = strings.TrimSpace(*source)
		}
	}
	if patch.Confirmed != nil {
		b.Confirmed = *patch.Confirmed
	}
	if err := ValidateTextbookMetadata(b); err != nil {
		return b, err
	}
	b.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	_, err = tx.Exec(`UPDATE textbooks SET title=?,publisher=?,edition=?,isbn=?,source_url=?,confirmed=?,updated_at=? WHERE id=?`, b.Title, b.Publisher, b.Edition, b.ISBN, b.SourceURL, b.Confirmed, b.UpdatedAt, id)
	if err != nil {
		return b, err
	}
	if patch.Confirmed != nil {
		_, err = tx.Exec(`UPDATE word_lists SET is_active=? WHERE id IN(SELECT word_list_id FROM textbook_lessons WHERE textbook_id=? AND status='published' AND word_list_id>0)`, b.Confirmed, id)
		if err != nil {
			return b, err
		}
	}
	if err = tx.Commit(); err != nil {
		return b, err
	}
	return s.GetTextbook(id, true)
}
func (s *Store) ArchiveTextbook(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = getTextbook(tx, id, true); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE word_lists SET is_active=0 WHERE id IN(SELECT word_list_id FROM textbook_lessons WHERE textbook_id=? AND word_list_id>0)`, id); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE textbooks SET archived=1,updated_at=? WHERE id=?`, time.Now().UTC().Format(time.RFC3339Nano), id); err != nil {
		return err
	}
	return tx.Commit()
}

const lessonColumns = `id,textbook_id,title,unit,page_start,page_end,printed_page_label,body_text,characters_json,words_json,status,revision,word_list_id,source_method,updated_at`

func scanTextbookLesson(row textbookScanner) (TextbookLesson, error) {
	var l TextbookLesson
	var chars, words string
	err := row.Scan(&l.ID, &l.TextbookID, &l.Title, &l.Unit, &l.PageStart, &l.PageEnd, &l.PrintedPageLabel, &l.BodyText, &chars, &words, &l.Status, &l.Revision, &l.WordListID, &l.SourceMethod, &l.UpdatedAt)
	if err != nil {
		return l, err
	}
	if err = json.Unmarshal([]byte(chars), &l.Characters); err != nil {
		return l, err
	}
	err = json.Unmarshal([]byte(words), &l.Words)
	return l, err
}
func getTextbookLesson(q textbookQuery, bookID, id int64) (TextbookLesson, error) {
	return scanTextbookLesson(q.QueryRow("SELECT "+lessonColumns+" FROM textbook_lessons WHERE textbook_id=? AND id=?", bookID, id))
}
func (s *Store) GetTextbookLesson(bookID, id int64) (TextbookLesson, error) {
	return getTextbookLesson(s.db, bookID, id)
}
func (s *Store) ListTextbookLessons(bookID int64, admin bool) ([]TextbookLesson, error) {
	where := ""
	if !admin {
		where = ` AND status='published' AND word_list_id IN(SELECT w.id FROM word_lists w JOIN textbooks b ON b.id=? WHERE w.is_active=1 AND w.subject=b.subject AND w.school_grade=b.school_grade AND w.semester=b.semester)`
	}
	args := []any{bookID}
	if !admin {
		args = append(args, bookID)
	}
	rows, err := s.db.Query("SELECT "+lessonColumns+" FROM textbook_lessons WHERE textbook_id=?"+where+" ORDER BY page_start,id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TextbookLesson, 0)
	for rows.Next() {
		l, err := scanTextbookLesson(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
func ValidateTextbookLesson(l *TextbookLesson, pages int) error {
	return ValidateTextbookLessonForSubject(l, pages, "chinese")
}

func ValidateTextbookLessonForSubject(l *TextbookLesson, pages int, subject string) error {
	l.Title = strings.TrimSpace(l.Title)
	l.Unit = strings.TrimSpace(l.Unit)
	l.PrintedPageLabel = strings.TrimSpace(l.PrintedPageLabel)
	if l.Title == "" || utf8.RuneCountInString(l.Title) > 120 || utf8.RuneCountInString(l.Unit) > 100 || utf8.RuneCountInString(l.PrintedPageLabel) > 100 {
		return textbookInvalid("课程名称、单元或印刷页码不正确")
	}
	if l.PageStart < 1 || l.PageEnd < l.PageStart || l.PageEnd > pages {
		return textbookInvalid("课程PDF页码超出教材范围")
	}
	if utf8.RuneCountInString(l.BodyText) > 10000 {
		return textbookInvalid("课程正文不能超过10000字")
	}
	if l.Characters == nil {
		l.Characters = []TextbookWord{}
	}
	if l.Words == nil {
		l.Words = []TextbookWord{}
	}
	isEnglish := strings.EqualFold(subject, "english")
	for index, list := range [][]TextbookWord{l.Characters, l.Words} {
		if len(list) > 100 {
			return textbookInvalid("每组最多100项")
		}
		seen := map[string]bool{}
		for i := range list {
			w := &list[i]
			w.Word = strings.TrimSpace(w.Word)
			w.Pinyin = strings.TrimSpace(w.Pinyin)
			w.Note = strings.TrimSpace(w.Note)
			n := utf8.RuneCountInString(w.Word)
			if isEnglish {
				if n < 1 || n > 60 || seen[strings.ToLower(w.Word)] {
					return textbookInvalid("英语词条应为1到60个字符，且同组不能重复")
				}
				seen[strings.ToLower(w.Word)] = true
			} else {
				if n < 1 || n > 16 || (index == 0 && n != 1) || seen[w.Word] {
					return textbookInvalid("生字应为单个汉字，词语为1到16个汉字，且同组不能重复")
				}
				for _, r := range w.Word {
					if !unicode.Is(unicode.Han, r) {
						return textbookInvalid("生字和词语只能包含汉字")
					}
				}
				seen[w.Word] = true
			}
			if utf8.RuneCountInString(w.Pinyin) > 200 || utf8.RuneCountInString(w.Note) > 300 {
				return textbookInvalid("拼音/音标或说明过长")
			}
		}
	}
	if l.SourceMethod == "" {
		l.SourceMethod = "manual"
	}
	switch l.SourceMethod {
	case "manual", "pdf_text", "ocr", "ai":
	default:
		return textbookInvalid("课程来源方式不正确")
	}
	return nil
}
func (s *Store) CreateTextbookLesson(l TextbookLesson) (TextbookLesson, error) {
	b, err := s.GetTextbook(l.TextbookID, true)
	if err != nil {
		return l, err
	}
	if err = ValidateTextbookLessonForSubject(&l, b.PageCount, b.Subject); err != nil {
		return l, err
	}
	chars, _ := json.Marshal(l.Characters)
	words, _ := json.Marshal(l.Words)
	l.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	l.Status = "draft"
	l.Revision = 1
	l.WordListID = 0
	res, err := s.db.Exec(`INSERT INTO textbook_lessons(textbook_id,title,unit,page_start,page_end,printed_page_label,body_text,characters_json,words_json,status,revision,word_list_id,source_method,updated_at)VALUES(?,?,?,?,?,?,?,?,?,'draft',1,0,?,?)`, l.TextbookID, l.Title, l.Unit, l.PageStart, l.PageEnd, l.PrintedPageLabel, l.BodyText, string(chars), string(words), l.SourceMethod, l.UpdatedAt)
	if err != nil {
		return l, err
	}
	l.ID, _ = res.LastInsertId()
	return l, nil
}
func (s *Store) UpdateTextbookLesson(bookID, id int64, l TextbookLesson, expected *int64) (TextbookLesson, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return l, err
	}
	defer tx.Rollback()
	b, err := getTextbook(tx, bookID, true)
	if err != nil {
		return l, err
	}
	old, err := getTextbookLesson(tx, bookID, id)
	if err != nil {
		return l, err
	}
	if expected != nil && *expected != old.Revision {
		return old, ErrTextbookConflict
	}
	if err = ValidateTextbookLessonForSubject(&l, b.PageCount, b.Subject); err != nil {
		return l, err
	}
	l.ID = id
	l.TextbookID = bookID
	l.Status = "draft"
	l.Revision = old.Revision + 1
	l.WordListID = old.WordListID
	l.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	chars, _ := json.Marshal(l.Characters)
	words, _ := json.Marshal(l.Words)
	_, err = tx.Exec(`UPDATE textbook_lessons SET title=?,unit=?,page_start=?,page_end=?,printed_page_label=?,body_text=?,characters_json=?,words_json=?,status='draft',revision=?,source_method=?,updated_at=? WHERE id=? AND textbook_id=?`, l.Title, l.Unit, l.PageStart, l.PageEnd, l.PrintedPageLabel, l.BodyText, string(chars), string(words), l.Revision, l.SourceMethod, l.UpdatedAt, id, bookID)
	if err != nil {
		return l, err
	}
	if old.WordListID > 0 {
		if _, err = tx.Exec(`UPDATE word_lists SET is_active=0 WHERE id=?`, old.WordListID); err != nil {
			return l, err
		}
	}
	return l, tx.Commit()
}
func (s *Store) PublishTextbookLesson(bookID, id, expected int64) (TextbookLesson, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return TextbookLesson{}, err
	}
	defer tx.Rollback()
	b, err := getTextbook(tx, bookID, true)
	if err != nil {
		return TextbookLesson{}, err
	}
	if !b.Confirmed {
		return TextbookLesson{}, ErrTextbookUnconfirmed
	}
	l, err := getTextbookLesson(tx, bookID, id)
	if err != nil {
		return l, err
	}
	if l.Revision != expected {
		return l, ErrTextbookConflict
	}
	if err = ValidateTextbookLessonForSubject(&l, b.PageCount, b.Subject); err != nil {
		return l, err
	}
	if len(l.Characters)+len(l.Words) == 0 {
		return l, textbookInvalid("发布前至少添加一个生字或词语")
	}
	var raw []byte
	if b.Subject == "english" {
		type enWord struct {
			Word     string `json:"word"`
			Phonetic string `json:"phonetic"`
			Meaning  string `json:"meaning"`
			Example  string `json:"example"`
		}
		enItems := make([]enWord, 0, len(l.Characters)+len(l.Words))
		seen := map[string]bool{}
		for _, group := range [][]TextbookWord{l.Characters, l.Words} {
			for _, w := range group {
				key := strings.ToLower(w.Word)
				if !seen[key] {
					enItems = append(enItems, enWord{Word: w.Word, Phonetic: w.Pinyin, Meaning: w.Note})
					seen[key] = true
				}
			}
		}
		raw, _ = json.Marshal(enItems)
	} else {
		items := make([]TextbookWord, 0, len(l.Characters)+len(l.Words))
		seen := map[string]bool{}
		for _, group := range [][]TextbookWord{l.Characters, l.Words} {
			for _, w := range group {
				if !seen[w.Word] {
					items = append(items, w)
					seen[w.Word] = true
				}
			}
		}
		raw, _ = json.Marshal(items)
	}
	var exists int
	if l.WordListID > 0 {
		_ = tx.QueryRow(`SELECT COUNT(*) FROM word_lists WHERE id=?`, l.WordListID).Scan(&exists)
	}
	if l.Status == "published" && exists > 0 {
		var active bool
		_ = tx.QueryRow(`SELECT is_active FROM word_lists WHERE id=?`, l.WordListID).Scan(&active)
		if active {
			return l, nil
		}
	}
	title := b.Title + " · " + l.Title
	legacyGrade := curriculum.Profile{SchoolGrade: b.SchoolGrade, Semester: b.Semester}.LegacyLevel()
	if exists > 0 {
		_, err = tx.Exec(`UPDATE word_lists SET subject=?,title=?,grade_level=?,school_grade=?,semester=?,items_json=?,is_active=1 WHERE id=?`, b.Subject, title, legacyGrade, b.SchoolGrade, b.Semester, string(raw), l.WordListID)
	} else {
		var result sql.Result
		result, err = tx.Exec(`INSERT INTO word_lists(subject,title,grade_level,school_grade,semester,items_json,is_active)VALUES(?,?,?,?,?,?,1)`, b.Subject, title, legacyGrade, b.SchoolGrade, b.Semester, string(raw))
		if err == nil {
			l.WordListID, _ = result.LastInsertId()
		}
	}
	if err != nil {
		return l, err
	}
	l.Status = "published"
	l.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	_, err = tx.Exec(`UPDATE textbook_lessons SET status='published',word_list_id=?,updated_at=? WHERE id=?`, l.WordListID, l.UpdatedAt, id)
	if err != nil {
		return l, err
	}
	return l, tx.Commit()
}

func initialTextbookProgress(bookID int64) TextbookProgress {
	return TextbookProgress{TextbookID: bookID, Page: 1}
}
func getTextbookProgress(q textbookQuery, bookID int64) (TextbookProgress, error) {
	p := initialTextbookProgress(bookID)
	err := q.QueryRow(`SELECT textbook_id,page,lesson_id,updated_at_ms,updated_at FROM textbook_progress WHERE textbook_id=?`, bookID).Scan(&p.TextbookID, &p.Page, &p.LessonID, &p.UpdatedAtMS, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	return p, err
}
func (s *Store) GetTextbookProgress(bookID int64) (TextbookProgress, error) {
	return getTextbookProgress(s.db, bookID)
}
func (s *Store) PutTextbookProgress(p TextbookProgress, admin bool, now time.Time) (TextbookProgress, bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return p, false, err
	}
	defer tx.Rollback()
	b, err := getTextbook(tx, p.TextbookID, admin)
	if err != nil {
		return p, false, err
	}
	if p.Page < 1 || p.Page > b.PageCount || p.LessonID < 0 {
		return p, false, textbookInvalid("阅读页码或课程不正确")
	}
	if p.LessonID > 0 {
		var n int
		err = tx.QueryRow(`SELECT COUNT(*) FROM textbook_lessons l JOIN word_lists w ON w.id=l.word_list_id AND w.is_active=1 WHERE l.id=? AND l.textbook_id=? AND l.status='published'`, p.LessonID, p.TextbookID).Scan(&n)
		if err != nil {
			return p, false, err
		}
		if n != 1 {
			return p, false, textbookInvalid("阅读课程未发布或不属于当前教材")
		}
	}
	if p.UpdatedAtMS < 0 {
		return p, false, textbookInvalid("阅读时间不正确")
	}
	if p.UpdatedAtMS == 0 {
		p.UpdatedAtMS = now.UnixMilli()
	}
	if p.UpdatedAtMS > now.Add(5*time.Minute).UnixMilli() {
		return p, false, textbookInvalid("阅读时间超前，请校准设备时间")
	}
	p.UpdatedAt = time.UnixMilli(p.UpdatedAtMS).UTC().Format(time.RFC3339Nano)
	current, err := getTextbookProgress(tx, p.TextbookID)
	if err != nil {
		return p, false, err
	}
	if p.UpdatedAtMS <= current.UpdatedAtMS {
		return current, false, nil
	}
	_, err = tx.Exec(`INSERT INTO textbook_progress(textbook_id,page,lesson_id,updated_at_ms,updated_at)VALUES(?,?,?,?,?) ON CONFLICT(textbook_id) DO UPDATE SET page=excluded.page,lesson_id=excluded.lesson_id,updated_at_ms=excluded.updated_at_ms,updated_at=excluded.updated_at WHERE excluded.updated_at_ms>textbook_progress.updated_at_ms`, p.TextbookID, p.Page, p.LessonID, p.UpdatedAtMS, p.UpdatedAt)
	if err != nil {
		return p, false, err
	}
	return p, true, tx.Commit()
}
