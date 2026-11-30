package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/store"
)

func TestStudySchedulesCRUD(t *testing.T) {
	s, _ := customServer(t)

	// Create schedule
	w := customRequest(s, "POST", "/api/v1/admin/schedules", `{"title":"开始写作业","time_of_day":"19:00","weekdays":"1,2,3,4,5","message":"七点啦，开始今天的作业吧"}`, "parent")
	if w.Code != 201 {
		t.Fatalf("create schedule failed: %d %s", w.Code, w.Body.String())
	}
	var created store.StudySchedule
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.ID <= 0 {
		t.Fatalf("decode created schedule failed: %v %s", err, w.Body.String())
	}

	// List schedules
	wList := customRequest(s, "GET", "/api/v1/schedules", "", "device")
	if wList.Code != 200 || !strings.Contains(wList.Body.String(), "开始写作业") {
		t.Fatalf("list schedules failed: %d %s", wList.Code, wList.Body.String())
	}

	// Update schedule
	wUpd := customRequest(s, "PUT", "/api/v1/admin/schedules/1", `{"title":"晚间阅读","time_of_day":"20:00","weekdays":"1,2,3,4,5,6,0","message":"开始阅读啦","enabled":false}`, "parent")
	if wUpd.Code != 200 || !strings.Contains(wUpd.Body.String(), "晚间阅读") {
		t.Fatalf("update schedule failed: %d %s", wUpd.Code, wUpd.Body.String())
	}

	// Delete schedule
	wDel := customRequest(s, "DELETE", "/api/v1/admin/schedules/1", "", "parent")
	if wDel.Code != 200 {
		t.Fatalf("delete schedule failed: %d %s", wDel.Code, wDel.Body.String())
	}
}

func TestEnglishReadScoringAndSpacedMistakeReview(t *testing.T) {
	if sc := calcEnglishReadScore("butterfly", "Butterfly!"); sc != 100 {
		t.Fatalf("expected 100 for exact match, got %d", sc)
	}
	if sc := calcEnglishReadScore("apple", "an apple please"); sc != 100 {
		t.Fatalf("expected 100 for contained word, got %d", sc)
	}
	if sc := calcEnglishReadScore("elephant", "cat"); sc >= 70 {
		t.Fatalf("expected low score for mismatch, got %d", sc)
	}

	s, _ := customServer(t)
	m, err := s.store.AddMistake(store.Mistake{
		Subject:       "math",
		GradeLevel:    "primary_low",
		SchoolGrade:   2,
		Semester:      "first",
		Question:      "7 × 8 = ?",
		UserAnswer:    "54",
		CorrectAnswer: "56",
	})
	if err != nil {
		t.Fatal(err)
	}
	// First remembered review moves to the 3-day checkpoint and remains unresolved.
	w1 := customRequest(s, "POST", "/api/v1/mistakes/1/review", `{"remembered":true}`, "device")
	if w1.Code != 200 || !strings.Contains(w1.Body.String(), `"review_count":1`) || !strings.Contains(w1.Body.String(), `"resolved":false`) {
		t.Fatalf("first review unexpected: %d %s", w1.Code, w1.Body.String())
	}
	// Forgot resets to 0
	wForgot := customRequest(s, "POST", "/api/v1/mistakes/1/review", `{"remembered":false}`, "device")
	if wForgot.Code != 200 || !strings.Contains(wForgot.Body.String(), `"review_count":0`) {
		t.Fatalf("forgot review unexpected: %d %s", wForgot.Code, wForgot.Body.String())
	}
	// Three remembered reviews complete the 1/3/7-day schedule and award the star once.
	_ = customRequest(s, "POST", "/api/v1/mistakes/1/review", `{"remembered":true}`, "device")
	w2 := customRequest(s, "POST", "/api/v1/mistakes/1/review", `{"remembered":true}`, "device")
	if w2.Code != 200 || !strings.Contains(w2.Body.String(), `"review_count":2`) || !strings.Contains(w2.Body.String(), `"next_interval_days":7`) {
		t.Fatalf("second review unexpected (id=%d): %d %s", m.ID, w2.Code, w2.Body.String())
	}
	w3 := customRequest(s, "POST", "/api/v1/mistakes/1/review", `{"remembered":true}`, "device")
	if w3.Code != 200 || !strings.Contains(w3.Body.String(), `"resolved":true`) || !strings.Contains(w3.Body.String(), `"stars_earned":1`) {
		t.Fatalf("third review unexpected (id=%d): %d %s", m.ID, w3.Code, w3.Body.String())
	}
}

func TestWordListUpdateWeeklyReportAndRealtimeWebhook(t *testing.T) {
	s, _ := customServer(t)
	var hits int32
	wh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer wh.Close()

	_ = s.store.SetSettings(map[string]string{
		"report_webhook_url":     wh.URL,
		"report_realtime_events": "true",
	})

	// Trigger child reply realtime event
	wReply := customRequest(s, "POST", "/api/v1/messages/reply", `{"message_id":0,"text":"好的爸爸我知道啦"}`, "device")
	if wReply.Code != 200 {
		t.Fatalf("reply failed: %d %s", wReply.Code, wReply.Body.String())
	}
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline) && atomic.LoadInt32(&hits) == 0; {
		time.Sleep(10 * time.Millisecond)
	}
	if atomic.LoadInt32(&hits) == 0 {
		t.Fatalf("expected realtime webhook push on child voice reply")
	}

	// Create and update WordList
	wCreate := customRequest(s, "POST", "/api/v1/admin/wordlists", `{"subject":"chinese","title":"第一课","school_grade":2,"semester":"first","items":[{"word":"春天","pinyin":"chūn tiān"}]}`, "parent")
	if wCreate.Code != 201 {
		t.Fatalf("create wordlist failed: %d %s", wCreate.Code, wCreate.Body.String())
	}
	var wl store.WordList
	_ = json.Unmarshal(wCreate.Body.Bytes(), &wl)
	wUpdate := customRequest(s, "PUT", "/api/v1/admin/wordlists/"+strings.TrimSpace(jsonNumber(wl.ID)), `{"subject":"chinese","title":"第一课（已修改）","school_grade":2,"semester":"first","items":[{"word":"春风","pinyin":"chūn fēng"}]}`, "parent")
	if wUpdate.Code != 200 || !strings.Contains(wUpdate.Body.String(), "春风") {
		t.Fatalf("update wordlist failed: %d %s", wUpdate.Code, wUpdate.Body.String())
	}

	// Weekly report
	wWeekly := customRequest(s, "GET", "/api/v1/admin/report/weekly", "", "parent")
	if wWeekly.Code != 200 || !strings.Contains(wWeekly.Body.String(), `"days"`) {
		t.Fatalf("weekly report failed: %d %s", wWeekly.Code, wWeekly.Body.String())
	}

	// Photo homework parse validation (non-image rejected cleanly)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("image", "bad.txt")
	_, _ = fw.Write([]byte("not an image"))
	mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/admin/ai/parse-homework-image", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "studyhub_admin", Value: s.adminSessionToken()})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 400 {
		t.Fatalf("expected 400 for non-image upload, got %d %s", rec.Code, rec.Body.String())
	}
}

func jsonNumber(id int64) string {
	b, _ := json.Marshal(id)
	return string(b)
}
