package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/store"
	"github.com/xiaoailx04/studyhub/internal/textbookpdf"
)

func textbookServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	s, st := customServer(t)
	s.cfg.DataDir = t.TempDir()
	inspect, extract := inspectTextbookPDF, extractTextbookPDF
	t.Cleanup(func() { inspectTextbookPDF = inspect; extractTextbookPDF = extract })
	inspectTextbookPDF = func(ctx context.Context, path string) (textbookpdf.Info, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return textbookpdf.Info{}, err
		}
		if !bytes.HasPrefix(data, []byte("%PDF-")) {
			return textbookpdf.Info{}, errors.New("bad fixture")
		}
		return textbookpdf.Info{Pages: 10}, nil
	}
	extractTextbookPDF = func(ctx context.Context, path string, start, end int) (textbookpdf.Extraction, error) {
		return textbookpdf.Extraction{Text: "小河和白云。", Method: "pdf_text"}, nil
	}
	return s, st
}
func importTextbook(t *testing.T, s *Server, term, source string, content []byte, auth string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range map[string]string{"title": "合成一年级教材", "school_grade": "1", "semester": term, "publisher": "测试出版社", "source_url": source} {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	part, err := mw.CreateFormFile("file", "../../evil.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(content)
	_ = mw.Close()
	r := httptest.NewRequest("POST", "/api/v1/admin/textbooks/import", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	if auth == "parent" {
		r.AddCookie(&http.Cookie{Name: "studyhub_admin", Value: s.adminSessionToken()})
	}
	if auth == "device" {
		r.Header.Set("X-Device-Token", s.cfg.DeviceToken)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}
func createTextbookAPI(t *testing.T, s *Server, term string) store.Textbook {
	t.Helper()
	w := importTextbook(t, s, term, "https://example.com/source", []byte("%PDF-1.4\nSynthetic fixture only\n"), "parent")
	if w.Code != 201 {
		t.Fatalf("import %d %s", w.Code, w.Body.String())
	}
	var b store.Textbook
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	return b
}
func confirmTextbookAPI(t *testing.T, s *Server, b store.Textbook) {
	t.Helper()
	w := customRequest(s, "PATCH", fmt.Sprintf("/api/v1/admin/textbooks/%d", b.ID), `{"confirmed":true}`, "parent")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}
func createLessonAPI(t *testing.T, s *Server, b store.Textbook) store.TextbookLesson {
	t.Helper()
	w := customRequest(s, "POST", fmt.Sprintf("/api/v1/admin/textbooks/%d/lessons", b.ID), `{"title":"第一课","unit":"第一单元","page_start":2,"page_end":3,"body_text":"小河和白云。","characters":[{"word":"河","pinyin":"hé","note":""}],"words":[{"word":"小河","pinyin":"xiǎo hé","note":""}],"status":"published","word_list_id":1}`, "parent")
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	var l store.TextbookLesson
	_ = json.Unmarshal(w.Body.Bytes(), &l)
	return l
}
func publishLessonAPI(t *testing.T, s *Server, b store.Textbook, l store.TextbookLesson) store.TextbookLesson {
	t.Helper()
	w := customRequest(s, "POST", fmt.Sprintf("/api/v1/admin/textbooks/%d/lessons/%d/publish", b.ID, l.ID), fmt.Sprintf(`{"confirmed":true,"expected_revision":%d}`, l.Revision), "parent")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var result struct {
		Lesson store.TextbookLesson `json:"lesson"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &result)
	return result.Lesson
}
func TestTextbookRoutesAuthenticationAndImportBoundaries(t *testing.T) {
	s, _ := textbookServer(t)
	for _, auth := range []string{"", "device"} {
		for _, tc := range []struct{ method, path string }{{"GET", "/api/v1/admin/textbooks"}, {"GET", "/api/v1/admin/textbooks/1"}, {"PATCH", "/api/v1/admin/textbooks/1"}, {"DELETE", "/api/v1/admin/textbooks/1"}, {"POST", "/api/v1/admin/textbooks/1/extract"}, {"POST", "/api/v1/admin/textbooks/1/lessons"}, {"PUT", "/api/v1/admin/textbooks/1/lessons/1"}, {"POST", "/api/v1/admin/textbooks/1/lessons/1/publish"}} {
			if w := customRequest(s, tc.method, tc.path, `{}`, auth); w.Code != 401 {
				t.Fatalf("admin auth %s %s %s=%d", auth, tc.method, tc.path, w.Code)
			}
		}
		if w := importTextbook(t, s, "first", "", []byte("%PDF-"), auth); w.Code != 401 {
			t.Fatal("import auth bypass")
		}
	}
	for _, path := range []string{"/api/v1/textbooks", "/api/v1/textbooks/1", "/api/v1/textbooks/1/pdf", "/api/v1/textbooks/1/progress"} {
		if w := customRequest(s, "GET", path, "", ""); w.Code != 401 {
			t.Fatal("shared auth bypass")
		}
	}
	for _, term := range []string{"", "all", "winter"} {
		if w := importTextbook(t, s, term, "", []byte("%PDF-1.4"), "parent"); w.Code != 400 {
			t.Fatalf("bad term accepted %s %d", term, w.Code)
		}
	}
	if w := importTextbook(t, s, "first", "", []byte("not a PDF"), "parent"); w.Code != 400 {
		t.Fatal("invalid PDF accepted")
	}
	inspector := inspectTextbookPDF
	inspectTextbookPDF = func(context.Context, string) (textbookpdf.Info, error) {
		return textbookpdf.Info{}, textbookpdf.ErrUnavailable
	}
	if w := importTextbook(t, s, "first", "", []byte("%PDF-1.4"), "parent"); w.Code != 503 {
		t.Fatalf("missing tool status %d", w.Code)
	}
	inspectTextbookPDF = inspector
	for _, query := range []string{"school_grade=10", "school_grade=-1", "semester=winter"} {
		if w := customRequest(s, "GET", "/api/v1/textbooks?"+query, "", "device"); w.Code != 400 {
			t.Fatal("invalid shelf profile accepted")
		}
	}
}
func TestTextbookImportConfirmPDFPublicationAndArchive(t *testing.T) {
	s, st := textbookServer(t)
	var hits atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer source.Close()
	content := []byte("%PDF-1.4\nSynthetic fixture only\n")
	w := importTextbook(t, s, "second", source.URL, content, "parent")
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	var b store.Textbook
	_ = json.Unmarshal(w.Body.Bytes(), &b)
	hash := sha256.Sum256(content)
	if b.Confirmed || b.SHA256 != hex.EncodeToString(hash[:]) || b.SizeBytes != int64(len(content)) || b.PageCount != 10 || strings.Contains(w.Body.String(), "file_name") || strings.Contains(w.Body.String(), s.cfg.DataDir) {
		t.Fatalf("bad imported metadata %s", w.Body.String())
	}
	if hits.Load() != 0 {
		t.Fatal("source metadata fetched")
	}
	for _, path := range []string{fmt.Sprintf("/api/v1/textbooks/%d", b.ID), b.PDFURL, fmt.Sprintf("/api/v1/textbooks/%d/progress", b.ID)} {
		if w := customRequest(s, "GET", path, "", "device"); w.Code != 404 {
			t.Fatalf("unconfirmed exposed %s %d", path, w.Code)
		}
	}
	r := httptest.NewRequest("GET", b.PDFURL, nil)
	r.AddCookie(&http.Cookie{Name: "studyhub_admin", Value: s.adminSessionToken()})
	r.Header.Set("Range", "bytes=0-7")
	pdf := httptest.NewRecorder()
	s.Handler().ServeHTTP(pdf, r)
	if pdf.Code != 206 || pdf.Body.String() != string(content[:8]) || pdf.Header().Get("Content-Type") != "application/pdf" || !strings.Contains(pdf.Header().Get("Cache-Control"), "private") {
		t.Fatalf("PDF preview %d %s", pdf.Code, pdf.Body.String())
	}
	confirmTextbookAPI(t, s, b)
	l := createLessonAPI(t, s, b)
	if l.Status != "draft" || l.WordListID != 0 {
		t.Fatal("draft forced publication")
	}
	detail := customRequest(s, "GET", fmt.Sprintf("/api/v1/textbooks/%d", b.ID), "", "device")
	if strings.Contains(detail.Body.String(), "第一课") {
		t.Fatal("draft exposed")
	}
	for _, body := range []string{`{}`, `{"confirmed":false,"expected_revision":1}`, `{"confirmed":true}`, `{"confirmed":true,"expected_revision":2}`} {
		w := customRequest(s, "POST", fmt.Sprintf("/api/v1/admin/textbooks/%d/lessons/%d/publish", b.ID, l.ID), body, "parent")
		if w.Code != 400 && w.Code != 409 {
			t.Fatalf("publish bypass %s %d", body, w.Code)
		}
	}
	l = publishLessonAPI(t, s, b, l)
	again := publishLessonAPI(t, s, b, l)
	if again.WordListID != l.WordListID {
		t.Fatal("duplicate publication list")
	}
	list, _ := st.GetWordList(l.WordListID)
	if !list.IsActive || list.Semester != "second" || list.SchoolGrade != 1 {
		t.Fatalf("wrong exact list %+v", list)
	}
	for _, tc := range []struct {
		term    string
		visible bool
	}{{"first", false}, {"second", true}, {"all", true}} {
		w := customRequest(s, "GET", "/api/v1/textbooks?school_grade=1&semester="+tc.term, "", "device")
		contains := strings.Contains(w.Body.String(), "合成一年级教材")
		if w.Code != 200 || contains != tc.visible {
			t.Fatalf("shelf %s: %s", tc.term, w.Body.String())
		}
	}
	// A lower-semester assignment is legal even when saved global profile is first.
	payload := fmt.Sprintf(`{"list_id":%d,"school_grade":1,"semester":"second","textbook_id":%d,"lesson_id":%d}`, l.WordListID, b.ID, l.ID)
	todoBody, _ := json.Marshal(map[string]any{"title": "教材听写", "subject": "chinese", "action_type": "chinese_dictation", "action_payload": payload})
	w = customRequest(s, "POST", "/api/v1/todos", string(todoBody), "parent")
	if w.Code != 201 {
		t.Fatalf("textbook task rejected %s", w.Body.String())
	}
	wrong := strings.Replace(payload, `"semester":"second"`, `"semester":"first"`, 1)
	todoBody, _ = json.Marshal(map[string]any{"title": "错误绑定", "subject": "chinese", "action_type": "chinese_dictation", "action_payload": wrong})
	if w = customRequest(s, "POST", "/api/v1/todos", string(todoBody), "parent"); w.Code != 400 {
		t.Fatal("misbound textbook task accepted")
	}
	stored, _ := st.GetTextbook(b.ID, true)
	path, _ := s.textbookFile(stored)
	w = customRequest(s, "DELETE", fmt.Sprintf("/api/v1/admin/textbooks/%d", b.ID), "", "parent")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("archive deleted physical PDF")
	}
	list, _ = st.GetWordList(l.WordListID)
	if list.IsActive {
		t.Fatal("archive did not deactivate generated list")
	}
	if w = customRequest(s, "GET", b.PDFURL, "", "device"); w.Code != 404 {
		t.Fatal("archive exposed PDF")
	}
}
func TestTextbookExtractionDraftIsUnsavedAndNeedsReview(t *testing.T) {
	s, st := textbookServer(t)
	b := createTextbookAPI(t, s, "first")
	path := fmt.Sprintf("/api/v1/admin/textbooks/%d/extract", b.ID)
	for _, body := range []string{`{"page_start":0,"page_end":2}`, `{"page_start":1,"page_end":6}`, `{"page_start":9,"page_end":11}`, `{"page_start":2,"page_end":1}`} {
		if w := customRequest(s, "POST", path, body, "parent"); w.Code != 400 {
			t.Fatal("invalid extraction pages accepted")
		}
	}
	w := customRequest(s, "POST", path, `{"page_start":2,"page_end":3}`, "parent")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var result struct {
		Text    string               `json:"text"`
		Method  string               `json:"method"`
		Warning string               `json:"warning"`
		Draft   store.TextbookLesson `json:"draft"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &result)
	if result.Draft.ID != 0 || result.Draft.Status != "draft" || result.Draft.BodyText != result.Text || len(result.Draft.Characters) == 0 || len(result.Draft.Words) != 0 || result.Warning == "" {
		t.Fatalf("bad extraction %s", w.Body.String())
	}
	if lessons, _ := st.ListTextbookLessons(b.ID, true); len(lessons) != 0 {
		t.Fatal("extraction silently persisted")
	}
	extractTextbookPDF = func(context.Context, string, int, int) (textbookpdf.Extraction, error) {
		return textbookpdf.Extraction{Method: "manual_required", Warning: "未识别到文字"}, nil
	}
	w = customRequest(s, "POST", path, `{"page_start":2,"page_end":3}`, "parent")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"method":"manual_required"`) || !strings.Contains(w.Body.String(), `"characters":[]`) {
		t.Fatal(w.Body.String())
	}
}
func TestTextbookProgressAPIKeepsOriginalReadingTime(t *testing.T) {
	s, _ := textbookServer(t)
	b := createTextbookAPI(t, s, "first")
	confirmTextbookAPI(t, s, b)
	path := fmt.Sprintf("/api/v1/textbooks/%d/progress", b.ID)
	at := time.Now().Add(-time.Minute).UnixMilli()
	for i, tc := range []struct {
		page    int
		at      int64
		applied bool
	}{{7, at, true}, {2, at - 1000, false}, {1, at, false}, {3, at + 1, true}} {
		w := customRequest(s, "PUT", path, fmt.Sprintf(`{"page":%d,"lesson_id":0,"updated_at_ms":%d}`, tc.page, tc.at), "device")
		var result struct {
			Applied  bool                   `json:"applied"`
			Progress store.TextbookProgress `json:"progress"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &result)
		want := 7
		if i == 3 {
			want = 3
		}
		if w.Code != 200 || result.Applied != tc.applied || result.Progress.Page != want {
			t.Fatalf("progress %d %d %s", i, w.Code, w.Body.String())
		}
	}
	for _, body := range []string{`{"page":0}`, `{"page":11}`, `{"page":1,"lesson_id":99999}`, fmt.Sprintf(`{"page":1,"updated_at_ms":%d}`, time.Now().Add(10*time.Minute).UnixMilli())} {
		if w := customRequest(s, "PUT", path, body, "device"); w.Code != 400 {
			t.Fatalf("invalid progress %s: %d", body, w.Code)
		}
	}
	if w := customRequest(s, "GET", path, "", "device"); w.Code != 200 || !strings.Contains(w.Body.String(), `"page":3`) {
		t.Fatal(w.Body.String())
	}
}
func TestTextbookExtractUsesOnlySelectedSourceForAI(t *testing.T) {
	s, st := textbookServer(t)
	s.llm = llm.NewClient()
	b := createTextbookAPI(t, s, "second")
	var sent string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		sent = string(raw)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": `{"characters":[{"word":"河","pinyin":"hé"},{"word":"猫","pinyin":"māo"}],"words":[{"word":"小河","pinyin":"xiǎo hé"},{"word":"不存在","pinyin":""}]}`}}}})
	}))
	defer upstream.Close()
	_ = st.SetSettings(map[string]string{"deepseek_api_key": "fixture", "deepseek_base_url": upstream.URL})
	_, _ = st.AddMistake(store.Mistake{Subject: "math", GradeLevel: "primary_low", Question: "私有学习记录不应发送"})
	w := customRequest(s, "POST", fmt.Sprintf("/api/v1/admin/textbooks/%d/extract", b.ID), `{"page_start":2,"page_end":3}`, "parent")
	if w.Code != 200 || !strings.Contains(sent, "一年级 · 下学期") || strings.Contains(sent, "私有学习记录") || strings.Contains(w.Body.String(), "不存在") || strings.Contains(w.Body.String(), `"word":"猫"`) || !strings.Contains(w.Body.String(), `"source_method":"ai"`) {
		t.Fatalf("AI source isolation %d %s %s", w.Code, w.Body.String(), sent)
	}
}

func TestTextbookLessonIDMismatchAndInvalidMetadata(t *testing.T) {
	s, _ := textbookServer(t)
	b := createTextbookAPI(t, s, "first")
	path := fmt.Sprintf("/api/v1/admin/textbooks/%d", b.ID)
	for _, body := range []string{`{"title":""}`, `{"source_url":"javascript:alert(1)"}`, `{"page_count":999}`, `{"school_grade":2}`, `{"semester":"second"}`} {
		if w := customRequest(s, "PATCH", path, body, "parent"); w.Code != 400 {
			t.Fatalf("invalid metadata %s status%d", body, w.Code)
		}
	}
	wrong := fmt.Sprintf(`{"textbook_id":%d,"title":"错误教材","page_start":1,"page_end":2}`, b.ID+99)
	if w := customRequest(s, "POST", path+"/lessons", wrong, "parent"); w.Code != 400 {
		t.Fatal("mismatched textbook accepted")
	}
	l := createLessonAPI(t, s, b)
	wrong = fmt.Sprintf(`{"id":%d,"title":"错误课程","page_start":1,"page_end":2}`, l.ID+99)
	if w := customRequest(s, "PUT", fmt.Sprintf("%s/lessons/%d", path, l.ID), wrong, "parent"); w.Code != 400 {
		t.Fatal("mismatched lesson accepted")
	}
}
