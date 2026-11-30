package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/music"
	"github.com/xiaoailx04/studyhub/internal/store"
)

func TestMultiChildProfileIsolationDeviceBindingAndBotRouting(t *testing.T) {
	s, st := customServer(t)
	var err error
	s.music, err = music.NewLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// 1. Create a second child profile ("妹妹", Grade 1, dog pet)
	wCreate := customRequest(s, "POST", "/api/v1/admin/profiles", `{"name":"妹妹","school_grade":1,"semester":"second","pet_kind":"dog"}`, "parent")
	if wCreate.Code != 201 {
		t.Fatalf("create child profile failed: %d %s", wCreate.Code, wCreate.Body.String())
	}
	var sister store.ChildProfile
	if err := json.Unmarshal(wCreate.Body.Bytes(), &sister); err != nil || sister.ID <= 1 {
		t.Fatalf("unexpected child profile: %v %s", err, wCreate.Body.String())
	}

	// 2. Assign different todos & stars to profile 1 vs profile 2
	today := time.Now().Format("2006-01-02")
	_, _ = st.CreateTodoForChild(1, store.Todo{TaskDate: today, Title: "哥哥数学作业", Subject: "math"})
	_, _ = st.CreateTodoForChild(sister.ID, store.Todo{TaskDate: today, Title: "妹妹拼音朗读", Subject: "chinese"})
	_, _ = st.AwardStarsForChild(1, 5, "哥哥奖励", "")
	_, _ = st.AwardStarsForChild(sister.ID, 12, "妹妹奖励", "")

	// Register a device and bind it to sister
	_, _ = st.UpsertDevice(store.Device{DeviceID: "lx04-sister", Model: "LX04"})
	wBind := customRequest(s, "PATCH", "/api/v1/admin/devices/lx04-sister/profile", fmt.Sprintf(`{"profile_id":%d}`, sister.ID), "parent")
	if wBind.Code != 200 {
		t.Fatalf("bind device profile failed: %d %s", wBind.Code, wBind.Body.String())
	}

	// 3. Bootstrap from lx04-sister sees ONLY sister's todos, stars, grade, and pet!
	req := httptest.NewRequest("GET", "/api/v1/bootstrap", nil)
	req.Header.Set("X-Device-Token", s.cfg.DeviceToken)
	req.Header.Set("X-Device-Id", "lx04-sister")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("sister bootstrap failed: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "妹妹拼音朗读") || strings.Contains(body, "哥哥数学作业") {
		t.Fatalf("expected isolated todos for sister, got: %s", body)
	}
	if !strings.Contains(body, `"stars_total":12`) || !strings.Contains(body, `"pet_kind":"dog"`) || !strings.Contains(body, `"school_grade":1`) {
		t.Fatalf("expected sister stars/pet/grade, got: %s", body)
	}

	// 4. Bot natural-language command routes by child name ("妹妹")
	if err := s.store.SetSettings(map[string]string{"bot_api_key": testBotToken}); err != nil {
		t.Fatal(err)
	}
	wBotSummary := customRequest(s, "POST", "/api/v1/bot/command", `{"text":"查一下妹妹今天的作业进度"}`, "bot")
	if wBotSummary.Code != 200 || !strings.Contains(wBotSummary.Body.String(), "妹妹拼音朗读") || strings.Contains(wBotSummary.Body.String(), "哥哥数学作业") {
		t.Fatalf("bot child routing failed: %d %s", wBotSummary.Code, wBotSummary.Body.String())
	}
	wBotProfiles := customRequest(s, "GET", "/api/v1/bot/profiles", "", "bot")
	if wBotProfiles.Code != 200 || !strings.Contains(wBotProfiles.Body.String(), "妹妹") {
		t.Fatalf("bot profiles failed: %d %s", wBotProfiles.Code, wBotProfiles.Body.String())
	}
}

func TestMultiGradeChineseAndEnglishTextbooks(t *testing.T) {
	s, st := customServer(t)

	// Create a Grade 4 English textbook, confirm, add lesson with English words, publish & assign task
	book, err := st.CreateTextbook(store.Textbook{
		Title: "四年级英语（人教PEP）", SchoolGrade: 4, Semester: "first", Subject: "english",
		Publisher: "人民教育出版社", Edition: "2024版",
		SHA256: strings.Repeat("b", 64), SizeBytes: 2048, PageCount: 40, FileName: "g4en.pdf",
	})
	if err != nil {
		t.Fatalf("create g4 english textbook failed: %v", err)
	}
	confirmed := true
	if _, err := st.PatchTextbook(book.ID, store.TextbookMetadataPatch{Confirmed: &confirmed}); err != nil {
		t.Fatalf("confirm g4 english textbook failed: %v", err)
	}
	lesson, err := st.CreateTextbookLesson(store.TextbookLesson{
		TextbookID: book.ID, Title: "Unit 1 My classroom", PageStart: 4, PageEnd: 6,
		Words: []store.TextbookWord{
			{Word: "classroom", Pinyin: "/ˈklɑːsruːm/", Note: "教室"},
			{Word: "blackboard", Pinyin: "/ˈblækbɔːd/", Note: "黑板"},
		},
	})
	if err != nil {
		t.Fatalf("create english lesson failed: %v", err)
	}
	pub, err := st.PublishTextbookLesson(book.ID, lesson.ID, lesson.Revision)
	if err != nil || pub.WordListID <= 0 {
		t.Fatalf("publish english lesson failed: %v %+v", err, pub)
	}
	wl, err := st.GetWordList(pub.WordListID)
	if err != nil || wl.Subject != "english" || wl.SchoolGrade != 4 || wl.GradeLevel != "primary_high" || !strings.Contains(string(wl.Items), `"phonetic":"/ˈklɑːsruːm/"`) {
		t.Fatalf("published english wordlist mismatch: %v %+v %s", err, wl, string(wl.Items))
	}

	// Validate assigning an English textbook todo passes validateTextbookTodo
	payload := fmt.Sprintf(`{"list_id":%d,"school_grade":4,"semester":"first","textbook_id":%d,"lesson_id":%d}`, pub.WordListID, book.ID, lesson.ID)
	todoBody, _ := json.Marshal(map[string]any{
		"title": "Unit 1 单词练习", "subject": "english", "action_type": "english_words", "action_payload": payload,
	})
	wTodo := customRequest(s, "POST", "/api/v1/todos", string(todoBody), "parent")
	if wTodo.Code != 201 {
		t.Fatalf("create english textbook todo failed: %d %s", wTodo.Code, wTodo.Body.String())
	}
}
