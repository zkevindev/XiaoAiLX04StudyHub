package api

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"github.com/xiaoailx04/studyhub/internal/store"
	"github.com/xiaoailx04/studyhub/internal/textbookpdf"
)

// Wrappers let isolated HTTP tests exercise upload/extraction without invoking
// external processes. Production always uses the local PDF package.
var inspectTextbookPDF = textbookpdf.Inspect
var extractTextbookPDF = textbookpdf.Extract
var textbookExtractSlots = make(chan struct{}, 1)

func (s *Server) registerTextbookRoutes() {
	s.mux.HandleFunc("GET /api/v1/admin/textbooks", s.requireAdmin(s.handleAdminTextbookList))
	s.mux.HandleFunc("POST /api/v1/admin/textbooks/import", s.requireAdmin(s.handleImportTextbook))
	s.mux.HandleFunc("GET /api/v1/admin/textbooks/{id}", s.requireAdmin(s.handleAdminTextbookDetail))
	s.mux.HandleFunc("PATCH /api/v1/admin/textbooks/{id}", s.requireAdmin(s.handlePatchTextbook))
	s.mux.HandleFunc("DELETE /api/v1/admin/textbooks/{id}", s.requireAdmin(s.handleArchiveTextbook))
	s.mux.HandleFunc("POST /api/v1/admin/textbooks/{id}/extract", s.requireAdmin(s.handleExtractTextbook))
	s.mux.HandleFunc("POST /api/v1/admin/textbooks/{id}/lessons", s.requireAdmin(s.handleCreateTextbookLesson))
	s.mux.HandleFunc("PUT /api/v1/admin/textbooks/{id}/lessons/{lessonId}", s.requireAdmin(s.handleUpdateTextbookLesson))
	s.mux.HandleFunc("POST /api/v1/admin/textbooks/{id}/lessons/{lessonId}/publish", s.requireAdmin(s.handlePublishTextbookLesson))
	s.mux.HandleFunc("GET /api/v1/textbooks", s.requireDeviceOrAdmin(s.handleDeviceTextbookList))
	s.mux.HandleFunc("GET /api/v1/textbooks/{id}", s.requireDeviceOrAdmin(s.handleDeviceTextbookDetail))
	s.mux.HandleFunc("GET /api/v1/textbooks/{id}/pdf", s.requireDeviceOrAdmin(s.handleTextbookPDF))
	s.mux.HandleFunc("GET /api/v1/textbooks/{id}/progress", s.requireDeviceOrAdmin(s.handleGetTextbookProgress))
	s.mux.HandleFunc("PUT /api/v1/textbooks/{id}/progress", s.requireDeviceOrAdmin(s.handlePutTextbookProgress))
}
func textbookPathID(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || id < 1 {
		writeError(w, 400, "教材或课程编号不正确")
		return 0, false
	}
	return id, true
}
func decodeTextbookJSON(w http.ResponseWriter, r *http.Request, body any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(body); err != nil {
		writeError(w, 400, "教材请求格式不正确")
		return false
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		writeError(w, 400, "教材请求格式不正确")
		return false
	}
	return true
}
func textbookError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, 404, "教材或课程不存在，尚未确认或已归档")
	case errors.Is(err, store.ErrTextbookConflict):
		writeError(w, 409, err.Error())
	case errors.Is(err, store.ErrTextbookUnconfirmed):
		writeError(w, 409, err.Error())
	case errors.Is(err, store.ErrTextbookInvalid):
		writeError(w, 400, err.Error())
	default:
		log.Printf("textbook operation: %v", err)
		writeError(w, 500, "教材操作暂未完成，请稍后重试")
	}
}
func (s *Server) handleAdminTextbookList(w http.ResponseWriter, r *http.Request) {
	books, err := s.store.ListTextbooks(nil, true)
	if err != nil {
		textbookError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": books, "capabilities": textbookpdf.Capabilities()})
}
func (s *Server) handleDeviceTextbookList(w http.ResponseWriter, r *http.Request) {
	p, err := s.queryProfile(r)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	books, err := s.store.ListTextbooks(&p, false)
	if err != nil {
		textbookError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": books})
}
func (s *Server) textbookDirectory() (string, error) {
	if strings.TrimSpace(s.cfg.DataDir) == "" {
		return "", fmt.Errorf("教材存储目录尚未配置")
	}
	dir := filepath.Join(s.cfg.DataDir, "textbooks")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}
func (s *Server) textbookFile(b store.Textbook) (string, error) {
	if b.FileName == "" || filepath.Base(b.FileName) != b.FileName || strings.ContainsAny(b.FileName, "/\\") {
		return "", fmt.Errorf("invalid stored textbook filename")
	}
	dir, err := s.textbookDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, b.FileName), nil
}
func (s *Server) handleImportTextbook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, textbookpdf.MaxBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			writeError(w, 413, "PDF不能超过50 MiB")
		} else {
			writeError(w, 400, "教材上传表单不正确")
		}
		return
	}
	defer r.MultipartForm.RemoveAll()
	if len(r.MultipartForm.File["file"]) != 1 {
		writeError(w, 400, "请选择一个PDF文件")
		return
	}
	year := 1
	if value := strings.TrimSpace(r.FormValue("school_grade")); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil {
			writeError(w, 400, "教材年级不正确")
			return
		}
		year = n
	}
	subj := strings.ToLower(strings.TrimSpace(r.FormValue("subject")))
	if subj == "" {
		subj = "chinese"
	}
	b := store.Textbook{Title: strings.TrimSpace(r.FormValue("title")), SchoolGrade: year, Semester: strings.TrimSpace(r.FormValue("semester")), Subject: subj, Publisher: strings.TrimSpace(r.FormValue("publisher")), Edition: strings.TrimSpace(r.FormValue("edition")), ISBN: strings.TrimSpace(r.FormValue("isbn")), SourceURL: strings.TrimSpace(r.FormValue("source_url"))}
	if err := store.ValidateTextbookMetadata(b); err != nil {
		textbookError(w, err)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, 400, "缺少教材PDF")
		return
	}
	defer file.Close()
	if header.Size > textbookpdf.MaxBytes {
		writeError(w, 413, "PDF不能超过50 MiB")
		return
	}
	s.importTextbook(w, r, b, file)
}

func (s *Server) importTextbook(w http.ResponseWriter, r *http.Request, b store.Textbook, file io.Reader) {
	dir, err := s.textbookDirectory()
	if err != nil {
		textbookError(w, err)
		return
	}
	temp, err := os.CreateTemp(dir, "upload-*.pdf")
	if err != nil {
		textbookError(w, err)
		return
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	defer temp.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(temp, hash), io.LimitReader(file, textbookpdf.MaxBytes+1))
	if err != nil {
		textbookError(w, err)
		return
	}
	if n > textbookpdf.MaxBytes {
		writeError(w, 413, "PDF不能超过50 MiB")
		return
	}
	if err = temp.Close(); err != nil {
		textbookError(w, err)
		return
	}
	info, err := inspectTextbookPDF(r.Context(), tempPath)
	if err != nil {
		if errors.Is(err, textbookpdf.ErrUnavailable) {
			writeError(w, 503, "服务器尚未配置PDF检查工具")
		} else {
			writeError(w, 400, "PDF无效、已加密、页数超出限制或无法解析")
		}
		return
	}
	b.SHA256 = hex.EncodeToString(hash.Sum(nil))
	b.SizeBytes = n
	b.PageCount = info.Pages
	b.FileName = "book-" + uuid.NewString() + ".pdf"
	finalPath := filepath.Join(dir, b.FileName)
	if err = os.Rename(tempPath, finalPath); err != nil {
		textbookError(w, err)
		return
	}
	created, err := s.store.CreateTextbook(b)
	if err != nil {
		_ = os.Remove(finalPath)
		textbookError(w, err)
		return
	}
	writeJSON(w, 201, created)
}
func (s *Server) textbookDetail(w http.ResponseWriter, r *http.Request, admin bool) {
	id, ok := textbookPathID(w, r, "id")
	if !ok {
		return
	}
	book, err := s.store.GetTextbook(id, admin)
	if err != nil {
		textbookError(w, err)
		return
	}
	lessons, err := s.store.ListTextbookLessons(id, admin)
	if err != nil {
		textbookError(w, err)
		return
	}
	progress, err := s.store.GetTextbookProgress(id)
	if err != nil {
		textbookError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"book": book, "lessons": lessons, "progress": progress})
}
func (s *Server) handleAdminTextbookDetail(w http.ResponseWriter, r *http.Request) {
	s.textbookDetail(w, r, true)
}
func (s *Server) handleDeviceTextbookDetail(w http.ResponseWriter, r *http.Request) {
	s.textbookDetail(w, r, s.isAdminAuthed(r))
}
func (s *Server) handlePatchTextbook(w http.ResponseWriter, r *http.Request) {
	id, ok := textbookPathID(w, r, "id")
	if !ok {
		return
	}
	var patch store.TextbookMetadataPatch
	if !decodeTextbookJSON(w, r, &patch) {
		return
	}
	book, err := s.store.PatchTextbook(id, patch)
	if err != nil {
		textbookError(w, err)
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "textbooks_updated"})
	writeJSON(w, 200, book)
}
func (s *Server) handleArchiveTextbook(w http.ResponseWriter, r *http.Request) {
	id, ok := textbookPathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.store.ArchiveTextbook(id); err != nil {
		textbookError(w, err)
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "textbooks_updated"})
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *Server) handleTextbookPDF(w http.ResponseWriter, r *http.Request) {
	id, ok := textbookPathID(w, r, "id")
	if !ok {
		return
	}
	book, err := s.store.GetTextbook(id, s.isAdminAuthed(r))
	if err != nil {
		textbookError(w, err)
		return
	}
	path, err := s.textbookFile(book)
	if err != nil {
		textbookError(w, err)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeError(w, 404, "教材文件暂不可用，请家长重新导入")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		textbookError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", `"`+book.SHA256+`"`)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="textbook-%d.pdf"`, book.ID))
	http.ServeContent(w, r, fmt.Sprintf("textbook-%d.pdf", book.ID), info.ModTime(), file)
}

type textbookLessonRequest struct {
	ID               int64                `json:"id"`
	TextbookID       int64                `json:"textbook_id"`
	Title            string               `json:"title"`
	Unit             string               `json:"unit"`
	PageStart        int                  `json:"page_start"`
	PageEnd          int                  `json:"page_end"`
	PrintedPageLabel string               `json:"printed_page_label"`
	BodyText         string               `json:"body_text"`
	Characters       []store.TextbookWord `json:"characters"`
	Words            []store.TextbookWord `json:"words"`
	Status           string               `json:"status"`
	Revision         int64                `json:"revision"`
	WordListID       int64                `json:"word_list_id"`
	SourceMethod     string               `json:"source_method"`
	UpdatedAt        string               `json:"updated_at"`
	ExpectedRevision *int64               `json:"expected_revision"`
}

func (q textbookLessonRequest) lesson(bookID int64) store.TextbookLesson {
	return store.TextbookLesson{TextbookID: bookID, Title: q.Title, Unit: q.Unit, PageStart: q.PageStart, PageEnd: q.PageEnd, PrintedPageLabel: q.PrintedPageLabel, BodyText: q.BodyText, Characters: q.Characters, Words: q.Words, SourceMethod: q.SourceMethod}
}
func (s *Server) handleCreateTextbookLesson(w http.ResponseWriter, r *http.Request) {
	id, ok := textbookPathID(w, r, "id")
	if !ok {
		return
	}
	var req textbookLessonRequest
	if !decodeTextbookJSON(w, r, &req) {
		return
	}
	if req.TextbookID != 0 && req.TextbookID != id {
		writeError(w, 400, "课程与教材编号不一致")
		return
	}
	lesson, err := s.store.CreateTextbookLesson(req.lesson(id))
	if err != nil {
		textbookError(w, err)
		return
	}
	writeJSON(w, 201, lesson)
}
func (s *Server) handleUpdateTextbookLesson(w http.ResponseWriter, r *http.Request) {
	id, ok := textbookPathID(w, r, "id")
	if !ok {
		return
	}
	lessonID, ok := textbookPathID(w, r, "lessonId")
	if !ok {
		return
	}
	var req textbookLessonRequest
	if !decodeTextbookJSON(w, r, &req) {
		return
	}
	if (req.TextbookID != 0 && req.TextbookID != id) || (req.ID != 0 && req.ID != lessonID) {
		writeError(w, 400, "课程与教材编号不一致")
		return
	}
	lesson, err := s.store.UpdateTextbookLesson(id, lessonID, req.lesson(id), req.ExpectedRevision)
	if err != nil {
		textbookError(w, err)
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "textbooks_updated"})
	writeJSON(w, 200, lesson)
}
func (s *Server) handlePublishTextbookLesson(w http.ResponseWriter, r *http.Request) {
	id, ok := textbookPathID(w, r, "id")
	if !ok {
		return
	}
	lessonID, ok := textbookPathID(w, r, "lessonId")
	if !ok {
		return
	}
	var req struct {
		Confirmed        bool   `json:"confirmed"`
		ExpectedRevision *int64 `json:"expected_revision"`
	}
	if !decodeTextbookJSON(w, r, &req) {
		return
	}
	if !req.Confirmed || req.ExpectedRevision == nil || *req.ExpectedRevision < 1 {
		writeError(w, 400, "请先复核草稿并明确确认发布，需提供当前版本")
		return
	}
	lesson, err := s.store.PublishTextbookLesson(id, lessonID, *req.ExpectedRevision)
	if err != nil {
		textbookError(w, err)
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "textbooks_updated"})
	writeJSON(w, 200, map[string]any{"lesson": lesson, "word_list_id": lesson.WordListID})
}
func (s *Server) handleExtractTextbook(w http.ResponseWriter, r *http.Request) {
	id, ok := textbookPathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		PageStart int    `json:"page_start"`
		PageEnd   int    `json:"page_end"`
		Title     string `json:"title"`
		Unit      string `json:"unit"`
	}
	if !decodeTextbookJSON(w, r, &req) {
		return
	}
	book, err := s.store.GetTextbook(id, true)
	if err != nil {
		textbookError(w, err)
		return
	}
	if req.PageStart < 1 || req.PageEnd < req.PageStart || req.PageEnd > book.PageCount || req.PageEnd-req.PageStart+1 > textbookpdf.MaxExtractPages {
		writeError(w, 400, "请选择教材范围内连续1到5页PDF页码")
		return
	}
	if utf8.RuneCountInString(req.Title) > 120 || utf8.RuneCountInString(req.Unit) > 100 {
		writeError(w, 400, "课程名称或单元过长")
		return
	}
	select {
	case textbookExtractSlots <- struct{}{}:
		defer func() { <-textbookExtractSlots }()
	default:
		writeError(w, 429, "正在提取教材，请稍后再试")
		return
	}
	path, err := s.textbookFile(book)
	if err != nil {
		textbookError(w, err)
		return
	}
	extraction, err := extractTextbookPDF(r.Context(), path, req.PageStart, req.PageEnd)
	if err != nil {
		log.Printf("extract textbook: %v", err)
		writeError(w, 422, "教材文字暂未提取成功，请缩小页码范围或手动填写")
		return
	}
	text := extraction.Text
	warning := extraction.Warning
	method := extraction.Method
	if strings.TrimSpace(text) == "" {
		method = "manual_required"
	}
	if utf8.RuneCountInString(text) > 10000 {
		text = string([]rune(text)[:10000])
		warning = appendTextbookWarning(warning, "文字较多，草稿仅保留前10000字，请缩小页码后复核")
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = fmt.Sprintf("第%d-%d页课程", req.PageStart, req.PageEnd)
	}
	draft := store.TextbookLesson{TextbookID: id, Title: title, Unit: strings.TrimSpace(req.Unit), PageStart: req.PageStart, PageEnd: req.PageEnd, BodyText: text, Characters: []store.TextbookWord{}, Words: []store.TextbookWord{}, Status: "draft", SourceMethod: method}
	if method == "manual_required" {
		draft.SourceMethod = "manual"
		warning = appendTextbookWarning(warning, "本页没有可靠文字，请对照PDF手动填写，核对后再保存发布")
	} else {
		seen := map[rune]bool{}
		for _, char := range text {
			if unicode.Is(unicode.Han, char) && !seen[char] {
				draft.Characters = append(draft.Characters, store.TextbookWord{Word: string(char), Note: "来源页候选，读音待家长确认"})
				seen[char] = true
				if len(draft.Characters) == 24 {
					break
				}
			}
		}
		warning = appendTextbookWarning(warning, "生字候选未经教材校对，请核对范围、读音和词语后发布")
		opts := s.llmOptionsForPurpose("textbook_draft")
		if s.llm != nil && strings.TrimSpace(opts.APIKey) != "" {
			profile, _ := curriculum.NewProfile(1, book.Semester)
			generated, genErr := s.llm.DraftTextbookLesson(r.Context(), opts, profile, text)
			if genErr == nil {
				draft.Characters = []store.TextbookWord{}
				for _, word := range generated.Characters {
					draft.Characters = append(draft.Characters, store.TextbookWord{Word: word.Word, Pinyin: word.Pinyin, Note: word.Note})
				}
				for _, word := range generated.Words {
					draft.Words = append(draft.Words, store.TextbookWord{Word: word.Word, Pinyin: word.Pinyin, Note: word.Note})
				}
				draft.SourceMethod = "ai"
				warning = appendTextbookWarning(warning, "AI仅整理所选原文，结果仍需家长逐项复核")
			} else {
				warning = appendTextbookWarning(warning, "AI暂未整理成功，保留本地原文和待确认候选")
			}
		}
	}
	writeJSON(w, 200, map[string]any{"text": text, "method": method, "warning": warning, "draft": draft})
}
func appendTextbookWarning(a, b string) string {
	if a == "" {
		return b
	}
	return a + "；" + b
}
func (s *Server) handleGetTextbookProgress(w http.ResponseWriter, r *http.Request) {
	id, ok := textbookPathID(w, r, "id")
	if !ok {
		return
	}
	if _, err := s.store.GetTextbook(id, s.isAdminAuthed(r)); err != nil {
		textbookError(w, err)
		return
	}
	p, err := s.store.GetTextbookProgress(id)
	if err != nil {
		textbookError(w, err)
		return
	}
	writeJSON(w, 200, p)
}
func (s *Server) handlePutTextbookProgress(w http.ResponseWriter, r *http.Request) {
	id, ok := textbookPathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		Page        int   `json:"page"`
		LessonID    int64 `json:"lesson_id"`
		UpdatedAtMS int64 `json:"updated_at_ms"`
	}
	if !decodeTextbookJSON(w, r, &req) {
		return
	}
	p, applied, err := s.store.PutTextbookProgress(store.TextbookProgress{TextbookID: id, Page: req.Page, LessonID: req.LessonID, UpdatedAtMS: req.UpdatedAtMS}, s.isAdminAuthed(r), time.Now())
	if err != nil {
		textbookError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"applied": applied, "progress": p})
}

// Existing non-textbook tasks keep their historical payload semantics.
func (s *Server) validateTextbookTodo(t store.Todo) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(t.ActionPayload), &raw); err != nil {
		return nil
	}
	_, bookField := raw["textbook_id"]
	_, lessonField := raw["lesson_id"]
	if !bookField && !lessonField {
		return nil
	}
	var p struct {
		TextbookID  int64  `json:"textbook_id"`
		LessonID    int64  `json:"lesson_id"`
		ListID      int64  `json:"list_id"`
		SchoolGrade int    `json:"school_grade"`
		Semester    string `json:"semester"`
	}
	if err := json.Unmarshal([]byte(t.ActionPayload), &p); err != nil {
		return store.ErrTextbookInvalid
	}
	validChinese := t.Subject == "chinese" && t.ActionType == "chinese_dictation"
	validEnglish := t.Subject == "english" && t.ActionType == "english_words"
	if (!validChinese && !validEnglish) || p.SchoolGrade < 1 || p.SchoolGrade > 9 || p.TextbookID < 1 || p.LessonID < 1 || p.ListID < 1 {
		return store.ErrTextbookInvalid
	}
	book, err := s.store.GetTextbook(p.TextbookID, false)
	if err != nil || book.Subject != t.Subject || book.SchoolGrade != p.SchoolGrade {
		return store.ErrTextbookInvalid
	}
	lesson, err := s.store.GetTextbookLesson(book.ID, p.LessonID)
	if err != nil || lesson.Status != "published" || lesson.WordListID != p.ListID || book.Semester != p.Semester {
		return store.ErrTextbookInvalid
	}
	list, err := s.store.GetWordList(p.ListID)
	if err != nil || !list.IsActive || list.Subject != book.Subject || list.SchoolGrade != book.SchoolGrade || list.Semester != book.Semester {
		return store.ErrTextbookInvalid
	}
	return nil
}
