package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/xiaoailx04/studyhub/internal/curriculum"
)

func (s *Server) ensureReviewTask(profileID int64, p curriculum.Profile, date string) error {
	created, err := s.store.EnsureReviewTaskForChild(profileID, p, date, time.Now())
	if err != nil {
		return err
	}
	if created != nil {
		s.hub.Broadcast(DeviceEvent{Type: "todo_created", Data: *created})
	}
	return nil
}

func (s *Server) handleReviewTask(w http.ResponseWriter, r *http.Request) {
	todoID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || todoID <= 0 {
		writeError(w, 400, "无效的复习任务 ID")
		return
	}
	p, err := s.queryProfile(r)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	pid := s.resolveRequestChildProfileID(r)
	items, err := s.store.ListReviewTaskMistakes(pid, p, todoID)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"todo_id": todoID, "profile_id": pid, "items": items, "count": len(items), "schedule": "1/3/7", "daily_limit": 6})
}

func (s *Server) handleAdminListReviewPlans(w http.ResponseWriter, r *http.Request) {
	pid := s.resolveRequestChildProfileID(r)
	items, err := s.store.ListReviewPlansForChild(pid, 50)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"profile_id":  pid,
		"items":       items,
		"summary":     s.store.ReviewSummaryForChild(pid, time.Now()),
		"schedule":    "1/3/7",
		"daily_limit": 6,
	})
}

func (s *Server) handleAdminUpdateReviewPlan(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "无效的错题 ID")
		return
	}
	var req struct {
		Action  string `json:"action"`
		DueDate string `json:"due_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	pid := s.resolveRequestChildProfileID(r)
	updated, err := s.store.UpdateReviewPlanForChild(pid, id, req.Action, req.DueDate, time.Now())
	if err != nil {
		status := 400
		if errors.Is(err, sql.ErrNoRows) {
			status = 404
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "item": updated})
}
