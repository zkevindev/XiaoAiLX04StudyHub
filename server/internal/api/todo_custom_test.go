package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/config"
	"github.com/xiaoailx04/studyhub/internal/store"
)

func customServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	seeded, err := st.ListTodos(time.Now().Format("2006-01-02"))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range seeded {
		if err := st.DeleteTodo(item.ID); err != nil {
			t.Fatal(err)
		}
	}
	return NewServer(config.Config{AdminPassword: "test-parent-password", DeviceToken: "test-device-token"}, st, nil, nil, nil, nil), st
}

const testBotToken = "test-independent-bot-token"

func customRequest(s *Server, method, path, body, auth string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if auth == "parent" {
		r.AddCookie(&http.Cookie{Name: "studyhub_admin", Value: s.adminSessionToken()})
	}
	if auth == "device" {
		r.Header.Set("X-Device-Token", s.cfg.DeviceToken)
	}
	if auth == "bot" {
		r.Header.Set("X-Bot-Token", testBotToken)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func batchJSON(t *testing.T, req todoBatchRequest) string {
	t.Helper()
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCustomTodoRoutesRequireParent(t *testing.T) {
	s, _ := customServer(t)
	for _, auth := range []string{"", "device"} {
		for _, tc := range []struct{ method, path string }{{"POST", "/api/v1/todos/batch"}, {"GET", "/api/v1/admin/todo-completions"}} {
			if w := customRequest(s, tc.method, tc.path, `{}`, auth); w.Code != 401 {
				t.Fatalf("%s %s auth=%q returned %d", tc.method, tc.path, auth, w.Code)
			}
		}
	}
}

func TestCustomTodoBatchVisibleToDeviceAndCompletionHistory(t *testing.T) {
	s, st := customServer(t)
	today := time.Now().Format("2006-01-02")
	req := todoBatchRequest{RequestID: "request-custom-one", TaskDate: today, Titles: []string{"  完成练习册第 12 页  ", "跳绳 100 次"}, Subject: "general", EstimatedMin: 10, AnnounceTTS: true}
	w := customRequest(s, "POST", "/api/v1/todos/batch", batchJSON(t, req), "parent")
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var result struct {
		Items    []store.Todo `json:"items"`
		Replayed bool         `json:"replayed"`
		Count    int          `json:"count"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 2 || result.Count != 2 || result.Replayed {
		t.Fatalf("bad batch response: %+v", result)
	}
	for _, item := range result.Items {
		if item.ActionType != "plain" || item.Status != "pending" || item.EstimatedMin != 10 || item.TaskDate != today {
			t.Fatalf("bad custom task: %+v", item)
		}
	}
	if result.Items[0].Title != "完成练习册第 12 页" {
		t.Fatal(result.Items[0].Title)
	}
	w = customRequest(s, "POST", "/api/v1/todos/batch", batchJSON(t, req), "parent")
	if w.Code != 200 {
		t.Fatalf("retry: %d %s", w.Code, w.Body.String())
	}
	var retry struct {
		Items    []store.Todo `json:"items"`
		Replayed bool         `json:"replayed"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &retry); err != nil {
		t.Fatal(err)
	}
	if !retry.Replayed || len(retry.Items) != 2 || retry.Items[0].ID != result.Items[0].ID {
		t.Fatalf("retry created different tasks: %+v", retry)
	}
	req.Titles[0] = "changed"
	if w = customRequest(s, "POST", "/api/v1/todos/batch", batchJSON(t, req), "parent"); w.Code != 409 {
		t.Fatalf("expected conflict: %d %s", w.Code, w.Body.String())
	}
	w = customRequest(s, "GET", "/api/v1/todos?date="+today, "", "device")
	var list struct {
		Items []store.Todo `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || w.Code != 200 || len(list.Items) != 2 {
		t.Fatalf("device list: %d %+v %v", w.Code, list, err)
	}
	path := fmt.Sprintf("/api/v1/todos/%d", result.Items[0].ID)
	var first struct {
		CompletedAt string `json:"completed_at"`
		Stars       int    `json:"stars_earned"`
	}
	w = customRequest(s, "PATCH", path, `{"status":"done"}`, "device")
	if err := json.Unmarshal(w.Body.Bytes(), &first); err != nil || w.Code != 200 || first.Stars != 1 || len(first.CompletedAt) != 5 {
		t.Fatalf("complete: %d %+v %v", w.Code, first, err)
	}
	w = customRequest(s, "PATCH", path, `{"status":"done"}`, "device")
	var repeated struct {
		Stars int `json:"stars_earned"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &repeated); err != nil || w.Code != 200 || repeated.Stars != 0 {
		t.Fatalf("duplicate stars: %d %+v %v", w.Code, repeated, err)
	}
	w = customRequest(s, "GET", "/api/v1/admin/todo-completions", "", "parent")
	var history struct {
		Items   []store.TodoCompletion `json:"items"`
		Days    int                    `json:"retention_days"`
		From    string                 `json:"from_date"`
		Through string                 `json:"through_date"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &history); err != nil || w.Code != 200 {
		t.Fatalf("history: %d %v", w.Code, err)
	}
	if len(history.Items) != 1 || history.Days != 15 || history.Through != today || history.From != store.CompletionCutoff(time.Now()).Format("2006-01-02") {
		t.Fatalf("history metadata: %+v", history)
	}
	if item := history.Items[0]; item.Title != result.Items[0].Title || item.TaskDate != today || item.Legacy {
		t.Fatalf("history snapshot: %+v", item)
	}
	if _, err := time.Parse(time.RFC3339, history.Items[0].CompletedAt); err != nil {
		t.Fatal(err)
	}
	if sum, err := st.GetStarSummary(); err != nil || sum.TotalStars != 1 {
		t.Fatalf("star total: %+v %v", sum, err)
	}
}

func TestCustomTodoBatchRejectsInvalidRequestsWithoutPartialWrites(t *testing.T) {
	s, st := customServer(t)
	base := todoBatchRequest{RequestID: "validation-request", TaskDate: "2026-11-25", Titles: []string{"有效任务"}, Subject: "general", EstimatedMin: 15}
	cases := []struct {
		name   string
		change func(*todoBatchRequest)
	}{
		{"empty", func(r *todoBatchRequest) { r.Titles = nil }},
		{"blank", func(r *todoBatchRequest) { r.Titles = []string{"有效任务", "  "} }},
		{"long title", func(r *todoBatchRequest) { r.Titles = []string{strings.Repeat("字", 201)} }},
		{"too many", func(r *todoBatchRequest) {
			r.Titles = make([]string, 51)
			for i := range r.Titles {
				r.Titles[i] = "任务"
			}
		}},
		{"invalid day", func(r *todoBatchRequest) { r.TaskDate = "2026-02-30" }},
		{"subject", func(r *todoBatchRequest) { r.Subject = "unknown" }},
		{"short id", func(r *todoBatchRequest) { r.RequestID = "short" }},
		{"negative minutes", func(r *todoBatchRequest) { r.EstimatedMin = -1 }},
		{"too many minutes", func(r *todoBatchRequest) { r.EstimatedMin = 121 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := base
			tc.change(&req)
			w := customRequest(s, "POST", "/api/v1/todos/batch", batchJSON(t, req), "parent")
			if w.Code != 400 {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
	valid := batchJSON(t, base)
	for _, body := range []string{`not json`, valid + ` {}`, strings.TrimSuffix(valid, "}") + `,"unknown":true}`, `{"request_id":"oversized-request","titles":["` + strings.Repeat("x", 65536) + `"]}`} {
		if w := customRequest(s, "POST", "/api/v1/todos/batch", body, "parent"); w.Code != 400 {
			t.Fatalf("malformed body accepted: %d", w.Code)
		}
	}
	all, err := st.ListTodos(base.TaskDate)
	if err != nil || len(all) != 0 {
		t.Fatalf("validation inserted tasks: %+v %v", all, err)
	}
}

func TestCustomTodoBatchAcceptsUnicodeBoundaryAndDefaults(t *testing.T) {
	s, _ := customServer(t)
	req := todoBatchRequest{RequestID: "unicode-boundary-request", Titles: []string{strings.Repeat("🌟", 200)}}
	w := customRequest(s, "POST", "/api/v1/todos/batch", batchJSON(t, req), "parent")
	if w.Code != 201 {
		t.Fatalf("200 Unicode code points rejected: %d %s", w.Code, w.Body.String())
	}
	var data struct {
		Items []store.Todo `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Items) != 1 || data.Items[0].EstimatedMin != 15 || data.Items[0].Subject != "general" || data.Items[0].TaskDate != time.Now().Format("2006-01-02") {
		t.Fatalf("defaults: %+v", data)
	}
}

func TestParentAssetsIncludeChecklistAndHistoryModule(t *testing.T) {
	s := &Server{cfg: config.Config{WebDir: "../../web"}, mux: http.NewServeMux()}
	s.registerRoutes()
	for _, tc := range []struct{ path, contains string }{
		{"/admin/", `todos-extra.js?v=`},
		{"/admin/todos-extra.js", `init();`},
		{"/admin/console.js", `page === 'history'`},
	} {
		w := customRequest(s, "GET", tc.path, "", "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), tc.contains) {
			t.Fatalf("missing parent asset %s: %d", tc.path, w.Code)
		}
	}
}
