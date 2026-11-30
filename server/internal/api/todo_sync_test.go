package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/store"
)

func TestOfflineCompletionAPIAndRewardDeduplication(t *testing.T) {
	s, st := customServer(t)
	today := time.Now().Format("2006-01-02")
	item, err := st.CreateTodo(store.Todo{TaskDate: today, Title: "离线纸质作业"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.CreateTodo(store.Todo{TaskDate: today, Title: "尚未完成"}); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/todos/%d/complete", item.ID)
	at := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	raw, _ := json.Marshal(map[string]any{"request_id": "device-offline-request", "completed_at": at.Format(time.RFC3339)})
	if w := customRequest(s, "POST", path, string(raw), ""); w.Code != 401 {
		t.Fatalf("unauthorized: %d", w.Code)
	}
	for i := 0; i < 2; i++ {
		w := customRequest(s, "POST", path, string(raw), "device")
		if w.Code != 200 {
			t.Fatalf("sync: %d %s", w.Code, w.Body.String())
		}
		var result struct {
			Status string `json:"status"`
			Stars  int    `json:"stars_earned"`
			Total  int    `json:"stars_total"`
			Replay bool   `json:"replayed"`
		}
		if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Status != "done" || result.Total != 1 || result.Replay != (i == 1) || result.Stars != 1-i {
			t.Fatalf("bad replay/rewards: %+v", result)
		}
	}
	history, err := st.ListTodoCompletions(time.Now())
	if err != nil || len(history) != 1 {
		t.Fatalf("history: %+v %v", history, err)
	}
	actual, err := time.Parse(time.RFC3339, history[0].CompletedAt)
	if err != nil || !actual.Equal(at) {
		t.Fatalf("incorrect completion time: %s %v", history[0].CompletedAt, err)
	}
	if _, err = st.UpdateTodo(item.ID, map[string]any{"status": "pending"}); err != nil {
		t.Fatal(err)
	}
	w := customRequest(s, "POST", path, string(raw), "device")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"pending"`) {
		t.Fatalf("retry overrode parent state: %d %s", w.Code, w.Body.String())
	}
}

func TestOfflineCompletionAPIValidationAndDeletedTask(t *testing.T) {
	s, st := customServer(t)
	item, err := st.CreateTodo(store.Todo{TaskDate: time.Now().Format("2006-01-02"), Title: "测试任务"})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/todos/%d/complete", item.ID)
	for _, tc := range []struct {
		body string
		code int
	}{
		{`{}`, 400}, {`not json`, 400},
		{`{"request_id":"short","completed_at":"2026-11-25T20:00:00+08:00"}`, 400},
		{`{"request_id":"bad-time-request","completed_at":"20:00"}`, 400},
		{fmt.Sprintf(`{"request_id":"expired-request","completed_at":%q}`, store.CompletionCutoff(time.Now()).Add(-time.Second).Format(time.RFC3339)), 410},
		{fmt.Sprintf(`{"request_id":"future-request","completed_at":%q}`, time.Now().Add(time.Hour).Format(time.RFC3339)), 422},
		{fmt.Sprintf(`{"request_id":"trailing-request","completed_at":%q} {}`, time.Now().Format(time.RFC3339)), 400},
	} {
		w := customRequest(s, "POST", path, tc.body, "device")
		if w.Code != tc.code {
			t.Fatalf("expected %d got %d: %s", tc.code, w.Code, w.Body.String())
		}
	}
	if err = st.DeleteTodo(item.ID); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"request_id":"deleted-request","completed_at":%q}`, time.Now().Format(time.RFC3339))
	if w := customRequest(s, "POST", path, body, "device"); w.Code != 404 {
		t.Fatalf("deleted task: %d %s", w.Code, w.Body.String())
	}
}
