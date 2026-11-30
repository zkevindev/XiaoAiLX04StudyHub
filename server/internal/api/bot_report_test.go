package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/store"
)

func TestDailyReportAndWebhookPush(t *testing.T) {
	s, st := customServer(t)
	today := time.Now().Format("2006-01-02")
	t1, _ := st.CreateTodo(store.Todo{TaskDate: today, Title: "语文听写第一课", Subject: "chinese", ActionType: "chinese_dictation", EstimatedMin: 15})
	_, _ = st.CreateTodo(store.Todo{TaskDate: today, Title: "数学口算15道", Subject: "math", ActionType: "math_quiz", EstimatedMin: 10})
	_, _ = st.UpdateTodo(t1.ID, map[string]any{"status": "done"})
	p := s.currentProfile()
	_, _ = st.AddMistake(store.Mistake{
		Subject:       "chinese",
		GradeLevel:    p.LegacyLevel(),
		SchoolGrade:   p.SchoolGrade,
		Semester:      p.Semester,
		Question:      "听写词语：春天（chūn tiān）",
		UserAnswer:    "听写未写对",
		CorrectAnswer: "春天",
	})

	var received map[string]any
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&received)
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer hook.Close()

	// Preview endpoint
	wPrev := customRequest(s, "GET", "/api/v1/admin/report/daily", "", "parent")
	if wPrev.Code != 200 || !strings.Contains(wPrev.Body.String(), "语文听写第一课") || !strings.Contains(wPrev.Body.String(), "春天") {
		t.Fatalf("unexpected daily report: %d %s", wPrev.Code, wPrev.Body.String())
	}

	// Test webhook push
	wTest := customRequest(s, "POST", "/api/v1/admin/report/test", `{"webhook_url":"`+hook.URL+`"}`, "parent")
	if wTest.Code != 200 {
		t.Fatalf("webhook test push failed: %d %s", wTest.Code, wTest.Body.String())
	}
	if received["event"] != "daily_report" || !strings.Contains(received["text"].(string), "已完成 1 / 2 项") {
		t.Fatalf("unexpected webhook payload: %+v", received)
	}

	// Scheduled push runs once per day and skips duplicate push on same date
	received = nil
	_ = st.SetSettings(map[string]string{
		"report_push_enabled": "true",
		"report_webhook_url":  hook.URL,
		"report_push_time":    "00:00",
	})
	s.maybePushScheduledReport(context.Background(), time.Now())
	if received == nil {
		t.Fatal("expected scheduled report to push")
	}
	received = nil
	s.maybePushScheduledReport(context.Background(), time.Now())
	if received != nil {
		t.Fatal("scheduled report pushed twice on same day")
	}
}

func TestDeviceAndBotCredentialsAreIndependent(t *testing.T) {
	s, st := customServer(t)
	if w := customRequest(s, "GET", "/api/v1/bot/devices", "", "device"); w.Code != 401 {
		t.Fatalf("device credential accessed an unconfigured bot endpoint: %d", w.Code)
	}
	if err := st.SetSettings(map[string]string{"bot_api_key": s.cfg.DeviceToken}); err != nil {
		t.Fatal(err)
	}
	if w := customRequest(s, "GET", "/api/v1/bot/devices", "", "device"); w.Code != 401 {
		t.Fatalf("shared device and bot credentials should be rejected: %d", w.Code)
	}
	if err := st.SetSettings(map[string]string{"bot_api_key": testBotToken}); err != nil {
		t.Fatal(err)
	}
	if w := customRequest(s, "GET", "/api/v1/bot/devices", "", "bot"); w.Code != 200 {
		t.Fatalf("independent bot access failed: %d", w.Code)
	}
	s.cfg.DeviceToken = ""
	if w := customRequest(s, "GET", "/api/v1/todos", "", ""); w.Code != 401 {
		t.Fatalf("anonymous device access with an empty device token: %d", w.Code)
	}
}

func TestBotAuthAndWeChatWorkflow(t *testing.T) {
	s, st := customServer(t)
	_ = st.SetSettings(map[string]string{"bot_api_key": "octop-secret-key-123"})

	botReq := func(method, path, body, bearer string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}

	// Reject missing/wrong token
	if w := botReq("GET", "/api/v1/bot/summary", "", ""); w.Code != 401 {
		t.Fatalf("expected 401 without token, got %d", w.Code)
	}
	if w := botReq("GET", "/api/v1/bot/summary", "", "wrong-key"); w.Code != 401 {
		t.Fatalf("expected 401 with wrong token, got %d", w.Code)
	}

	// Assign homework via natural-language command (fallback splitter when LLM key empty)
	wAssign := botReq("POST", "/api/v1/bot/command", `{"text":"布置作业：语文听写生字；数学口算15道；专注阅读20分钟"}`, "octop-secret-key-123")
	if wAssign.Code != 201 {
		t.Fatalf("bot assign failed: %d %s", wAssign.Code, wAssign.Body.String())
	}
	if !strings.Contains(wAssign.Body.String(), "已为") || !strings.Contains(wAssign.Body.String(), "3 项作业") {
		t.Fatalf("unexpected assign response: %s", wAssign.Body.String())
	}

	// Query summary via natural-language command
	wQuery := botReq("POST", "/api/v1/bot/command", `{"text":"查一下今天作业完成情况"}`, "octop-secret-key-123")
	if wQuery.Code != 200 || !strings.Contains(wQuery.Body.String(), "语文听写生字") {
		t.Fatalf("bot query failed: %d %s", wQuery.Code, wQuery.Body.String())
	}

	// Send parent message via natural-language command
	wMsg := botReq("POST", "/api/v1/bot/command", `{"text":"告诉孩子：写完作业记得喝水","sender":"妈妈"}`, "octop-secret-key-123")
	if wMsg.Code != 200 || !strings.Contains(wMsg.Body.String(), "写完作业记得喝水") {
		t.Fatalf("bot message failed: %d %s", wMsg.Code, wMsg.Body.String())
	}

	// Award stars via natural-language command
	wStars := botReq("POST", "/api/v1/bot/command", `{"text":"给孩子加2颗星，主动收拾书桌"}`, "octop-secret-key-123")
	if wStars.Code != 200 || !strings.Contains(wStars.Body.String(), "+2") {
		t.Fatalf("bot stars failed: %d %s", wStars.Code, wStars.Body.String())
	}

	// Self-installer script & manifest require auth and render valid configured script
	if wNoAuth := botReq("GET", "/api/v1/bot/install.sh", "", ""); wNoAuth.Code != 401 {
		t.Fatalf("expected 401 for install.sh without auth, got %d", wNoAuth.Code)
	}
	wInstall := botReq("GET", "/api/v1/bot/install.sh?url=http://10.0.0.5:8765", "", "octop-secret-key-123")
	if wInstall.Code != 200 || !strings.Contains(wInstall.Body.String(), "STUDYHUB_URL='http://10.0.0.5:8765'") || !strings.Contains(wInstall.Body.String(), "STUDYHUB_BOT_TOKEN='octop-secret-key-123'") {
		t.Fatalf("unexpected install.sh response: %d", wInstall.Code)
	}
	if wBadURL := botReq("GET", "/api/v1/bot/install.sh?url=ftp://evil", "", "octop-secret-key-123"); wBadURL.Code != 400 {
		t.Fatalf("expected 400 for invalid install url, got %d", wBadURL.Code)
	}
	wManifest := botReq("GET", "/api/v1/bot/manifest", "", "octop-secret-key-123")
	if wManifest.Code != 200 || !strings.Contains(wManifest.Body.String(), "/api/v1/bot/install.sh") {
		t.Fatalf("unexpected manifest response: %d %s", wManifest.Code, wManifest.Body.String())
	}
}
