package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/store"
)

func reviewRequest(s *Server, method, path, body, auth string, profileID int64) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if auth == "parent" {
		r.AddCookie(&http.Cookie{Name: "studyhub_admin", Value: s.adminSessionToken()})
	} else if auth == "device" {
		r.Header.Set("X-Device-Token", s.cfg.DeviceToken)
	}
	if profileID > 1 {
		r.Header.Set("X-Child-Profile", fmt.Sprint(profileID))
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func decodeReviewResponse[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %d response: %v: %s", w.Code, err, w.Body.String())
	}
	return out
}

func autoReviewTodo(t *testing.T, items []store.Todo) store.Todo {
	t.Helper()
	var found store.Todo
	for _, item := range items {
		if item.ActionType == "mistake_review" {
			if found.ID != 0 {
				t.Fatalf("duplicate automatic review tasks: %+v", items)
			}
			found = item
		}
	}
	return found
}

func TestReviewTaskDailyLimitProgressAndCompletion(t *testing.T) {
	s, st := customServer(t)
	p := s.currentProfile()
	mistakes := make([]store.Mistake, 0, 7)
	for i := 0; i < 7; i++ {
		m, err := st.AddMistakeForChild(1, store.Mistake{Subject: "math", GradeLevel: p.LegacyLevel(), SchoolGrade: p.SchoolGrade, Semester: p.Semester, Question: fmt.Sprintf("%d + 1 = ?", i+1), UserAnswer: "0", CorrectAnswer: fmt.Sprint(i + 2)})
		if err != nil {
			t.Fatal(err)
		}
		if m.NextReviewAt == "" {
			t.Fatal("new mistake did not receive a next-day review schedule")
		}
		if _, err := st.UpdateReviewPlanForChild(1, m.ID, "resume", "", time.Now()); err != nil {
			t.Fatal(err)
		}
		mistakes = append(mistakes, m)
	}

	path := "/api/v1/todos?date=" + time.Now().Format("2006-01-02")
	w := customRequest(s, "GET", path, "", "device")
	if w.Code != 200 {
		t.Fatalf("list todos: %d %s", w.Code, w.Body.String())
	}
	listed := decodeReviewResponse[struct {
		Items []store.Todo `json:"items"`
	}](t, w)
	task := autoReviewTodo(t, listed.Items)
	firstPlan, _ := st.GetReviewPlanForChild(1, mistakes[0].ID)
	if task.ID == 0 || task.Status != "pending" || !strings.Contains(task.ActionPayload, `"count":6`) {
		t.Fatalf("unexpected automatic review task: %+v; all=%+v; summary=%+v; first=%+v", task, listed.Items, st.ReviewSummaryForChild(1, time.Now()), firstPlan)
	}

	w = customRequest(s, "GET", path, "", "device")
	listedAgain := decodeReviewResponse[struct {
		Items []store.Todo `json:"items"`
	}](t, w)
	if len(listedAgain.Items) != len(listed.Items) || autoReviewTodo(t, listedAgain.Items).ID != task.ID {
		t.Fatalf("review task was not idempotent: first=%+v second=%+v", listed.Items, listedAgain.Items)
	}

	taskPath := fmt.Sprintf("/api/v1/review/task/%d", task.ID)
	w = customRequest(s, "GET", taskPath, "", "device")
	session := decodeReviewResponse[struct {
		Items []store.Mistake `json:"items"`
		Count int             `json:"count"`
	}](t, w)
	if w.Code != 200 || session.Count != 6 || len(session.Items) != 6 {
		t.Fatalf("unexpected review session: %d %s", w.Code, w.Body.String())
	}
	seventh, err := st.GetReviewPlanForChild(1, mistakes[6].ID)
	if err != nil || seventh.ReviewTodoID != 0 {
		t.Fatalf("daily limit did not leave seventh item unassigned: %+v, %v", seventh, err)
	}

	for _, item := range session.Items {
		w = customRequest(s, "POST", fmt.Sprintf("/api/v1/mistakes/%d/review", item.ID), `{"remembered":true}`, "device")
		result := decodeReviewResponse[map[string]any](t, w)
		if w.Code != 200 || result["review_count"] != float64(1) || result["next_interval_days"] != float64(3) || result["resolved"] != false {
			t.Fatalf("first scheduled review failed: %d %s", w.Code, w.Body.String())
		}
	}
	w = customRequest(s, "GET", taskPath, "", "device")
	session = decodeReviewResponse[struct {
		Items []store.Mistake `json:"items"`
		Count int             `json:"count"`
	}](t, w)
	if session.Count != 0 || len(session.Items) != 0 {
		t.Fatalf("completed items remain in review task: %s", w.Body.String())
	}

	w = customRequest(s, "PATCH", fmt.Sprintf("/api/v1/todos/%d", task.ID), `{"status":"done"}`, "device")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"done"`) {
		t.Fatalf("complete review todo: %d %s", w.Code, w.Body.String())
	}
	w = customRequest(s, "GET", path, "", "device")
	finalList := decodeReviewResponse[struct {
		Items []store.Todo `json:"items"`
	}](t, w)
	finalTask := autoReviewTodo(t, finalList.Items)
	if finalTask.ID != task.ID || finalTask.Status != "done" || len(finalList.Items) != len(listed.Items) {
		t.Fatalf("finished daily task reopened or duplicated: %+v", finalList.Items)
	}
}

func TestReviewPlanControlsAndChildIsolation(t *testing.T) {
	s, st := customServer(t)
	p := s.currentProfile()
	second, err := st.CreateChildProfile(store.ChildProfile{Name: "二宝", SchoolGrade: p.SchoolGrade, Semester: p.Semester})
	if err != nil {
		t.Fatal(err)
	}
	firstMistake, _ := st.AddMistakeForChild(1, store.Mistake{Subject: "math", GradeLevel: p.LegacyLevel(), SchoolGrade: p.SchoolGrade, Semester: p.Semester, Question: "大宝的错题", CorrectAnswer: "1"})
	secondMistake, _ := st.AddMistakeForChild(second.ID, store.Mistake{Subject: "chinese", GradeLevel: p.LegacyLevel(), SchoolGrade: p.SchoolGrade, Semester: p.Semester, Question: "二宝的错题", CorrectAnswer: "字"})
	if _, err := st.UpdateReviewPlanForChild(second.ID, secondMistake.ID, "resume", "", time.Now()); err != nil {
		t.Fatal(err)
	}

	w := reviewRequest(s, "GET", "/api/v1/admin/review/plans", "", "parent", second.ID)
	plans := decodeReviewResponse[struct {
		Items []store.Mistake `json:"items"`
	}](t, w)
	if w.Code != 200 || len(plans.Items) != 1 || plans.Items[0].ID != secondMistake.ID {
		t.Fatalf("child review plans leaked: %d %s", w.Code, w.Body.String())
	}
	w = reviewRequest(s, "PATCH", fmt.Sprintf("/api/v1/admin/review/plans/%d", secondMistake.ID), `{"action":"pause"}`, "parent", 1)
	if w.Code != 404 {
		t.Fatalf("cross-child plan update returned %d: %s", w.Code, w.Body.String())
	}
	w = reviewRequest(s, "POST", fmt.Sprintf("/api/v1/mistakes/%d/review", secondMistake.ID), `{"remembered":true}`, "device", 1)
	if w.Code != 404 {
		t.Fatalf("cross-child review returned %d: %s", w.Code, w.Body.String())
	}

	w = reviewRequest(s, "PATCH", fmt.Sprintf("/api/v1/admin/review/plans/%d", secondMistake.ID), `{"action":"pause"}`, "parent", second.ID)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"review_paused":true`) {
		t.Fatalf("pause failed: %d %s", w.Code, w.Body.String())
	}
	w = reviewRequest(s, "PATCH", fmt.Sprintf("/api/v1/admin/review/plans/%d", secondMistake.ID), `{"action":"resume"}`, "parent", second.ID)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"review_paused":false`) {
		t.Fatalf("resume failed: %d %s", w.Code, w.Body.String())
	}
	w = reviewRequest(s, "PATCH", fmt.Sprintf("/api/v1/admin/review/plans/%d", secondMistake.ID), `{"action":"due_date","due_date":"2099-01-02"}`, "parent", second.ID)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "2099-01-02") {
		t.Fatalf("due date failed: %d %s", w.Code, w.Body.String())
	}
	w = reviewRequest(s, "PATCH", fmt.Sprintf("/api/v1/admin/review/plans/%d", secondMistake.ID), `{"action":"due_date","due_date":"2020-01-02"}`, "parent", second.ID)
	if w.Code != 400 {
		t.Fatalf("past due date accepted: %d %s", w.Code, w.Body.String())
	}

	w = reviewRequest(s, "GET", "/api/v1/todos?date="+time.Now().Format("2006-01-02"), "", "device", second.ID)
	listed := decodeReviewResponse[struct {
		Items []store.Todo `json:"items"`
	}](t, w)
	if task := autoReviewTodo(t, listed.Items); task.ID != 0 {
		t.Fatalf("future second-child task materialized unexpectedly: %+v", task)
	}
	firstPlan, err := st.GetReviewPlanForChild(1, firstMistake.ID)
	if err != nil || firstPlan.ReviewCount != 0 || firstPlan.Reviewed {
		t.Fatalf("first child's plan changed during isolation checks: %+v, %v", firstPlan, err)
	}
}

func TestReviewResumeBackfillsPendingTask(t *testing.T) {
	s, st := customServer(t)
	p := s.currentProfile()
	m, err := st.AddMistakeForChild(1, store.Mistake{Subject: "math", GradeLevel: p.LegacyLevel(), SchoolGrade: p.SchoolGrade, Semester: p.Semester, Question: "9 + 9 = ?", CorrectAnswer: "18"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateReviewPlanForChild(1, m.ID, "resume", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/todos?date=" + time.Now().Format("2006-01-02")
	w := customRequest(s, "GET", path, "", "device")
	listed := decodeReviewResponse[struct {
		Items []store.Todo `json:"items"`
	}](t, w)
	task := autoReviewTodo(t, listed.Items)
	if task.ID == 0 {
		t.Fatalf("missing initial review task: %s", w.Body.String())
	}
	planPath := fmt.Sprintf("/api/v1/admin/review/plans/%d", m.ID)
	if w = customRequest(s, "PATCH", planPath, `{"action":"tomorrow"}`, "parent"); w.Code != 200 {
		t.Fatalf("postpone: %d %s", w.Code, w.Body.String())
	}
	if w = customRequest(s, "PATCH", planPath, `{"action":"resume"}`, "parent"); w.Code != 200 {
		t.Fatalf("resume: %d %s", w.Code, w.Body.String())
	}
	w = customRequest(s, "GET", path, "", "device")
	listed = decodeReviewResponse[struct {
		Items []store.Todo `json:"items"`
	}](t, w)
	if reused := autoReviewTodo(t, listed.Items); reused.ID != task.ID || !strings.Contains(reused.ActionPayload, `"count":1`) {
		t.Fatalf("pending task was not reused: before=%+v after=%+v", task, listed.Items)
	}
	w = customRequest(s, "GET", fmt.Sprintf("/api/v1/review/task/%d", task.ID), "", "device")
	session := decodeReviewResponse[struct {
		Count int `json:"count"`
	}](t, w)
	if session.Count != 1 {
		t.Fatalf("resumed item not assigned to existing task: %s", w.Body.String())
	}
	plan, err := st.GetReviewPlanForChild(1, m.ID)
	if err != nil || plan.ReviewTodoID != task.ID {
		t.Fatalf("stored assignment mismatch: %+v, %v", plan, err)
	}
}
